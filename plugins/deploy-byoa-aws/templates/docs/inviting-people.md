# Adding people to the app

Delivered at handover by the `deploy-byoa-aws` plugin. It is yours from now on: edit it freely.

If the app signs people in (`services.auth` in `albitor.yaml`), it is **invite-only** unless you
chose self sign-up (`sign_up: open`) when you planned it. In an invite-only app nobody can register
themselves: you add each person. **The platform sends no sign-in email at all** in this mode: no
invitation, no verification code and no password-reset message. People get their temporary password
from you, in person or over a channel you trust.

## Your own first sign-in

When the app was built, the platform created your account with the address you use there and
showed you a temporary password once. Sign in at the app's address with that address and that
password. The app then asks you to choose a password of your own; nobody else ever knows it. The
temporary password is used for that first sign-in only, and re-deploying the app never changes the
password you chose.

## To add someone

1. Sign in and open **People** in the app. Only members of the user-admin group see it; you, the
   owner, are one.
2. Choose **Add person**, enter their email address and, if the app has roles, their role.
3. The app shows a temporary password **once**. Give it to them, with the app's address, yourself.
4. At their first sign-in they choose a password of their own.

From the same screen you can **reset a password** (a new temporary password is shown once, and the
person chooses another when they sign in) and **disable** or **re-enable** an account. A disabled
person cannot sign in; nothing they created is deleted. To share the work, promote a second
people-admin from the same screen, so the app never depends on one person.

You can also add a person from the platform. It asks the app, in your own AWS account, to create the
account, and shows you a temporary password once to give them; nothing else is run from this
repository. It takes about a minute to appear on the People screen.

## If you are locked out

Anyone who is not the owner asks an admin to reset their password from **People**. If the owner
cannot sign in (a forgotten password, or the account was disabled):

1. On the platform, ask for owner recovery. It shows you a new temporary password once.
2. Wait about a minute. The app sets that password on your account and re-enables it, from inside
   your own AWS account; there is nothing to run here.
3. Sign in with your address and the temporary password, then choose a password of your own.

## Accounts you did not create

The `preview` deploy (`dev` in an app made before 0.15.0) also seeds accounts on `*.invalid` addresses, which receive no mail: a demo account
for trying the app on handover day, and verifier accounts the platform's checks sign in with. Their
passwords are held in the app's secret store, not in this repository. Do not add anyone at an
`*.invalid` address.

## If the app lets anyone register

With `sign_up: open` anyone with an email address can create an account and confirm it with a code
emailed to them, and there is no People screen.

If the app has roles, your own account is still made for you, in the role that manages people,
because nobody who registers gets that role by themselves. The platform shows you its temporary
password once, as described above. If you had already signed up with your address and confirmed it,
keep using your own password: the account is only given the role. If you lose the temporary password
or it expires (after 7 days), ask the platform for owner recovery. An app with no roles has no owner
account: register like anyone else.
