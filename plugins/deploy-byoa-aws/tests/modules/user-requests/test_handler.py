"""Offline tests for handler.py: fakes stand in for SSM and Cognito, so no AWS account is read."""

import datetime
import json
import os
import sys
import unittest

# The handler is seeded into apps from the plugin's templates; its tests stay here.
sys.path.insert(0, os.path.join(
    os.path.dirname(__file__), "..", "..", "..",
    "templates", "infrastructure", "aws", "modules", "user-requests", "handler",
))
import handler  # noqa: E402

PREFIX = "/albitor/apps/shop/secrets/"
NOW = 1_800_000_000.0
ID = "0123456789abcdef0123456789abcdef"
NAME = PREFIX + "ALBITOR_USER_REQUEST_preview_" + ID


class NotFound(Exception):
    pass


class Exists(Exception):
    pass


class NoUser(Exception):
    pass


class FakeSSM:
    class exceptions:
        ParameterNotFound = NotFound

    def __init__(self, params):
        self.params = params  # name -> (value, modified epoch)
        self.puts = {}

    def get_parameter(self, Name, WithDecryption=False):
        if Name not in self.params:
            raise NotFound()
        value, modified = self.params[Name]
        return {"Parameter": {"Value": value, "LastModifiedDate": datetime.datetime.fromtimestamp(modified, datetime.timezone.utc)}}

    def delete_parameter(self, Name):
        if Name not in self.params:
            raise NotFound()
        del self.params[Name]

    def put_parameter(self, Name, Value, Type, Overwrite):
        self.puts[Name] = Value


class FakeIDP:
    class exceptions:
        UsernameExistsException = Exists
        UserNotFoundException = NoUser

    def __init__(self, existing=()):
        self.users = set(existing)
        self.calls = []

    def admin_create_user(self, **kw):
        if kw["Username"] in self.users:
            raise Exists()
        self.users.add(kw["Username"])
        self.calls.append(("create", kw))

    def admin_add_user_to_group(self, **kw):
        self.calls.append(("group", kw))

    def admin_set_user_password(self, **kw):
        if kw["Username"] not in self.users:
            raise NoUser()
        self.calls.append(("password", kw))

    def admin_enable_user(self, **kw):
        self.calls.append(("enable", kw))


def event(name=NAME, op="Create"):
    return {"detail": {"name": name, "operation": op}}


def req(**kw):
    base = {"v": 1, "environment": "preview", "requested_at": "2027-01-15T07:59:50Z"}
    base.update(kw)
    return json.dumps(base)


class HandlerTest(unittest.TestCase):
    def setUp(self):
        os.environ.update(
            USER_POOL_ID="eu-west-2_abc",
            APP_ENVIRONMENT="preview",
            SECRETS_PARAMETER_PREFIX=PREFIX,
            REQUEST_TTL_SECONDS="900",
            INVITE_ONLY="true",
            ALLOWED_GROUPS=json.dumps(["editors", "user-admins"]),
        )

    def run_event(self, params, idp, ev=None, age=10):
        ssm = FakeSSM({k: (v, NOW - age) for k, v in params.items()})
        out = handler.handler(ev or event(), None, ssm=ssm, idp=idp, now=NOW)
        return out, ssm

    def test_invite_only_invite_suppresses_the_email_and_removes_the_request(self):
        idp = FakeIDP()
        out, ssm = self.run_event(
            {NAME: req(kind="invite", email="Ann@Example.com", group="editors", temporary_password="Tmp-pass-12345")}, idp
        )
        self.assertEqual(out, {"status": "ok", "outcome": "invited"})
        create = idp.calls[0][1]
        self.assertEqual(create["Username"], "ann@example.com")
        self.assertEqual(create["MessageAction"], "SUPPRESS")
        self.assertEqual(create["TemporaryPassword"], "Tmp-pass-12345")
        self.assertEqual(idp.calls[1][0], "group")
        self.assertNotIn(NAME, ssm.params, "the request holds a password and must be removed")
        result = ssm.puts[PREFIX + "ALBITOR_USER_RESULT_preview_" + ID]
        self.assertNotIn("Tmp-pass", result)
        self.assertNotIn("example.com", result)

    def test_open_invite_lets_the_pool_email(self):
        os.environ["INVITE_ONLY"] = "false"
        idp = FakeIDP()
        out, _ = self.run_event({NAME: req(kind="invite", email="ann@example.com")}, idp)
        self.assertEqual(out["outcome"], "invited")
        self.assertEqual(idp.calls[0][1]["DesiredDeliveryMediums"], ["EMAIL"])
        self.assertNotIn("MessageAction", idp.calls[0][1])

    def test_invite_of_an_existing_person_changes_nothing(self):
        idp = FakeIDP(existing=["ann@example.com"])
        out, _ = self.run_event(
            {NAME: req(kind="invite", email="ann@example.com", group="editors", temporary_password="Tmp-pass-12345")}, idp
        )
        self.assertEqual(out["outcome"], "exists")
        self.assertEqual(idp.calls, [])

    def test_invite_refuses_an_undeclared_or_reserved_group(self):
        for group in ("admins", "platform-seeded"):
            idp = FakeIDP()
            out, _ = self.run_event(
                {NAME: req(kind="invite", email="ann@example.com", group=group, temporary_password="Tmp-pass-12345")}, idp
            )
            self.assertEqual(out["status"], "refused")
            self.assertEqual(idp.calls, [])

    def test_invite_refuses_a_reserved_address_and_a_missing_password(self):
        idp = FakeIDP()
        out, _ = self.run_event({NAME: req(kind="invite", email="x@albitor.invalid", temporary_password="Tmp-pass-12345")}, idp)
        self.assertEqual(out["status"], "refused")
        out, _ = self.run_event({NAME: req(kind="invite", email="ann@example.com")}, idp)
        self.assertEqual(out["status"], "refused")
        self.assertEqual(idp.calls, [])

    def test_recover_owner_sets_a_temporary_password_and_enables(self):
        idp = FakeIDP(existing=["owner@example.com"])
        out, ssm = self.run_event(
            {NAME: req(kind="recover_owner", temporary_password="Tmp-pass-12345"), PREFIX + "ALBITOR_OWNER_EMAIL": "Owner@Example.com"},
            idp,
        )
        self.assertEqual(out["outcome"], "recovered")
        self.assertEqual([c[0] for c in idp.calls], ["password", "enable"])
        self.assertFalse(idp.calls[0][1]["Permanent"])
        self.assertEqual(idp.calls[0][1]["Username"], "owner@example.com")
        self.assertNotIn(NAME, ssm.params)

    def test_recover_owner_ignores_an_address_in_the_request(self):
        idp = FakeIDP(existing=["owner@example.com", "victim@example.com"])
        self.run_event(
            {
                NAME: req(kind="recover_owner", email="victim@example.com", temporary_password="Tmp-pass-12345"),
                PREFIX + "ALBITOR_OWNER_EMAIL": "owner@example.com",
            },
            idp,
        )
        self.assertEqual(idp.calls[0][1]["Username"], "owner@example.com")

    def test_recover_owner_works_in_an_open_app(self):
        os.environ["INVITE_ONLY"] = "false"
        idp = FakeIDP(existing=["owner@example.com"])
        out, _ = self.run_event(
            {NAME: req(kind="recover_owner", temporary_password="Tmp-pass-12345"), PREFIX + "ALBITOR_OWNER_EMAIL": "owner@example.com"},
            idp,
        )
        self.assertEqual(out["outcome"], "recovered")
        self.assertEqual([c[0] for c in idp.calls], ["password", "enable"])
        self.assertFalse(idp.calls[0][1]["Permanent"])

    def test_recover_owner_without_an_account_is_refused(self):
        os.environ["INVITE_ONLY"] = "false"
        idp = FakeIDP()
        out, _ = self.run_event(
            {NAME: req(kind="recover_owner", temporary_password="Tmp-pass-12345"), PREFIX + "ALBITOR_OWNER_EMAIL": "owner@example.com"},
            idp,
        )
        self.assertEqual(out["status"], "refused")
        self.assertNotIn("enable", [c[0] for c in idp.calls])

    def test_a_stale_request_is_refused_and_removed(self):
        idp = FakeIDP()
        out, ssm = self.run_event(
            {NAME: req(kind="invite", email="ann@example.com", temporary_password="Tmp-pass-12345")}, idp, age=901
        )
        self.assertEqual(out["status"], "refused")
        self.assertEqual(idp.calls, [])
        self.assertNotIn(NAME, ssm.params)

    def test_a_request_made_long_ago_is_refused_even_if_written_just_now(self):
        idp = FakeIDP()
        out, _ = self.run_event(
            {NAME: req(kind="invite", requested_at="2027-01-14T07:59:50Z", email="ann@example.com", temporary_password="Tmp-pass-12345")}, idp
        )
        self.assertEqual(out["status"], "refused")
        self.assertEqual(idp.calls, [])

    def test_another_environment_is_refused(self):
        idp = FakeIDP()
        out, _ = self.run_event(
            {NAME: req(kind="invite", environment="live", email="ann@example.com", temporary_password="Tmp-pass-12345")}, idp
        )
        self.assertEqual(out["status"], "refused")
        self.assertEqual(idp.calls, [])

    def test_events_for_other_names_or_operations_are_ignored(self):
        idp = FakeIDP()
        for ev in (
            event(name=PREFIX + "ALBITOR_USER_REQUEST_live_" + ID),
            event(name=PREFIX + "SOME_API_KEY"),
            event(op="Delete"),
        ):
            out, _ = self.run_event({NAME: req(kind="invite")}, idp, ev=ev)
            self.assertEqual(out, {"status": "ignored"})

    def test_a_redelivered_event_after_the_request_is_gone_is_a_no_op(self):
        idp = FakeIDP()
        out, ssm = self.run_event({}, idp)
        self.assertEqual(out, {"status": "ignored"})
        self.assertEqual(ssm.puts, {})

    def test_a_failure_reports_the_class_not_the_message(self):
        class Boom(Exception):
            pass

        class BadIDP(FakeIDP):
            def admin_create_user(self, **kw):
                raise Boom("password Tmp-pass-12345 rejected")

        out, ssm = self.run_event({NAME: req(kind="invite", email="ann@example.com", temporary_password="Tmp-pass-12345")}, BadIDP())
        self.assertEqual(out, {"status": "failed", "reason": "Boom"})
        self.assertNotIn(NAME, ssm.params)


if __name__ == "__main__":
    unittest.main()
