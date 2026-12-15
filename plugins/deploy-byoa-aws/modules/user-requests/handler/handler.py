"""Applies the people requests the platform writes to the app's own secret store.

The platform writes one SecureString per request, at
<secret-store prefix>ALBITOR_USER_REQUEST_<environment>_<id>, through the secret-provision role
the account owner granted. An EventBridge rule on that name prefix invokes this function with the
Parameter Store change event. The function reads the request, applies it to this app's user pool,
deletes the request and leaves a small result next to it.

The contract (version 1) is documented in the plugin README ("People requests").

Request payload (JSON):
  v                 1
  kind              "invite" | "recover_owner"
  environment       must equal this stack's environment
  requested_at      RFC 3339 UTC, when the platform made the request
  email             invite only: the address to invite
  group             invite only, optional: a group the app declares
  temporary_password
                    invite_only apps: the password to set (no email is sent). Open apps: absent,
                    the pool emails its own. recover_owner: the new temporary password.

recover_owner takes no address: the account it acts on is the one named by the
ALBITOR_OWNER_EMAIL parameter in the same store.

A request older than REQUEST_TTL_SECONDS, by requested_at and by the parameter's own
LastModifiedDate (a write that was retried late carries an old requested_at), is refused.
Nothing secret is logged or written to a result.
"""

import datetime
import json
import os
import re
import time

REQUEST_PREFIX = "ALBITOR_USER_REQUEST_"
RESULT_PREFIX = "ALBITOR_USER_RESULT_"
OWNER_EMAIL_NAME = "ALBITOR_OWNER_EMAIL"
# The platform's reserved pool group for seeded accounts: never assignable by a request.
RESERVED_GROUP = "platform-seeded"
EMAIL_RE = re.compile(r"^[a-z0-9._%+-]{1,64}@[a-z0-9-]+(\.[a-z0-9-]+)*\.[a-z]{2,}$")
NAME_RE = re.compile(r"^(/[A-Za-z0-9._-]+)+/" + REQUEST_PREFIX + r"[a-z][a-z0-9]{1,8}_[A-Za-z0-9]{8,64}$")

_clients = {}


def _client(name):
    if name not in _clients:
        import boto3  # bundled with the Lambda runtime

        _clients[name] = boto3.client(name)
    return _clients[name]


class Refused(Exception):
    """A request that is not applied; the message is safe to record."""


def _config():
    return {
        "pool": os.environ["USER_POOL_ID"],
        "environment": os.environ["APP_ENVIRONMENT"],
        "prefix": os.environ["SECRETS_PARAMETER_PREFIX"],
        "ttl": int(os.environ.get("REQUEST_TTL_SECONDS", "900")),
        "invite_only": os.environ.get("INVITE_ONLY", "true") == "true",
        "groups": json.loads(os.environ.get("ALLOWED_GROUPS", "[]")),
    }


def handler(event, _context, ssm=None, idp=None, now=None):
    ssm = ssm or _client("ssm")
    idp = idp or _client("cognito-idp")
    cfg = _config()
    name = (event.get("detail") or {}).get("name", "")
    op = (event.get("detail") or {}).get("operation", "")
    if op not in ("Create", "Update"):
        return {"status": "ignored"}
    wanted = cfg["prefix"] + REQUEST_PREFIX + cfg["environment"] + "_"
    if not name.startswith(wanted) or not NAME_RE.match(name):
        return {"status": "ignored"}

    request_id = name[len(wanted):]
    try:
        got = ssm.get_parameter(Name=name, WithDecryption=True)
    except ssm.exceptions.ParameterNotFound:
        # Already applied and removed: a redelivered event is a no-op.
        return {"status": "ignored"}
    param = got["Parameter"]
    try:
        outcome = apply_request(cfg, param, ssm, idp, now or time.time())
        result = {"status": "ok", "outcome": outcome}
    except Refused as exc:
        result = {"status": "refused", "reason": str(exc)}
    except Exception as exc:  # noqa: BLE001 - report the class only: a message may carry the request
        result = {"status": "failed", "reason": type(exc).__name__}
    _finish(cfg, ssm, name, request_id, result, now or time.time())
    print(json.dumps({"msg": "user_request", "id": request_id, **result}))
    return result


def apply_request(cfg, param, ssm, idp, now):
    modified = param["LastModifiedDate"].timestamp()
    age = now - modified
    if age > cfg["ttl"] or age < -300:
        raise Refused("the request is older than %d seconds" % cfg["ttl"])
    try:
        req = json.loads(param["Value"])
    except ValueError:
        raise Refused("the request is not JSON")
    if not isinstance(req, dict) or req.get("v") != 1:
        raise Refused("unsupported request version")
    try:
        made = datetime.datetime.fromisoformat(str(req.get("requested_at", "")).replace("Z", "+00:00")).timestamp()
    except ValueError:
        raise Refused("the request has no valid requested_at")
    if now - made > cfg["ttl"] or made - now > 300:
        raise Refused("the request is older than %d seconds" % cfg["ttl"])
    if req.get("environment") != cfg["environment"]:
        raise Refused("the request is for another environment")
    kind = req.get("kind")
    if kind == "invite":
        return _invite(cfg, req, idp)
    if kind == "recover_owner":
        return _recover_owner(cfg, req, ssm, idp)
    raise Refused("unknown request kind")


def _valid_password(value):
    return isinstance(value, str) and 8 <= len(value) <= 256 and value.isprintable()


def _invite(cfg, req, idp):
    email = str(req.get("email", "")).strip().lower()
    if not EMAIL_RE.match(email) or len(email) > 254 or email.endswith(".invalid"):
        raise Refused("the address is not a plain email address")
    group = req.get("group") or ""
    if group and (group == RESERVED_GROUP or group not in cfg["groups"]):
        raise Refused("the group is not one this app declares")
    password = req.get("temporary_password")
    args = {
        "UserPoolId": cfg["pool"],
        "Username": email,
        "UserAttributes": [{"Name": "email", "Value": email}, {"Name": "email_verified", "Value": "true"}],
    }
    if cfg["invite_only"]:
        if not _valid_password(password):
            raise Refused("an invite-only app needs a temporary password in the request")
        args.update(TemporaryPassword=password, MessageAction="SUPPRESS")
    else:
        args.update(DesiredDeliveryMediums=["EMAIL"])
    try:
        idp.admin_create_user(**args)
        outcome = "invited"
    except idp.exceptions.UsernameExistsException:
        # Never reset a person who already has an account.
        outcome = "exists"
    if group and outcome == "invited":
        idp.admin_add_user_to_group(UserPoolId=cfg["pool"], Username=email, GroupName=group)
    return outcome


def _recover_owner(cfg, req, ssm, idp):
    if not cfg["invite_only"]:
        raise Refused("this app lets anyone register; the owner recovers with Forgot your password")
    password = req.get("temporary_password")
    if not _valid_password(password):
        raise Refused("the request carries no temporary password")
    try:
        email = ssm.get_parameter(Name=cfg["prefix"] + OWNER_EMAIL_NAME, WithDecryption=True)["Parameter"]["Value"]
    except ssm.exceptions.ParameterNotFound:
        raise Refused("the owner's address is not in the secret store")
    email = email.strip().lower()
    if not EMAIL_RE.match(email):
        raise Refused("the owner's address in the secret store is not an email address")
    try:
        idp.admin_set_user_password(UserPoolId=cfg["pool"], Username=email, Password=password, Permanent=False)
    except idp.exceptions.UserNotFoundException:
        raise Refused("the owner has no account in this pool yet; deploy seeds it")
    idp.admin_enable_user(UserPoolId=cfg["pool"], Username=email)
    return "recovered"


def _finish(cfg, ssm, name, request_id, result, now):
    """Remove the request (it may hold a password) and leave a result with no secret in it."""
    try:
        ssm.delete_parameter(Name=name)
    except ssm.exceptions.ParameterNotFound:
        pass
    body = dict(result, at=time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now)))
    ssm.put_parameter(
        Name=cfg["prefix"] + RESULT_PREFIX + cfg["environment"] + "_" + request_id,
        Value=json.dumps(body),
        Type="String",
        Overwrite=True,
    )
