# Alerts from sites whose page is closed

On a Mac and on Android, a site you let notify you can reach you with its page closed, as in
Chrome. The site sends its message to Google's push service, and Project B gets it from there.

With Project B closed:

- **On Android** the message still comes. Android starts Project B in the background for a moment,
  with no window, and it closes again.
- **On a Mac** the message comes soon after you next open Project B.

On Android the messages come through Google Play services, so a phone without it gets none.

## When Project B contacts Google

Only once a site you let notify you asks for these messages. Letting a site notify you is what
allows it: there is no other switch. On Android, Google Play services makes the connection, as it
does for your other apps. On a Mac, from then on Project B connects each time it runs, about ten
seconds after it starts, to:

- **android.clients.google.com**, to register this copy of Project B, and to start or end a site's
  messages;
- **mtalk.google.com**, the connection the messages come on, open while Project B runs.

With no such site, it contacts neither.

## What Google learns

That this copy of Project B has messages from a site's server, when each one comes, and the
address you connect from. It can't read a message: the site locks it for Project B alone.

## Stop it

Turn the messages off on the site, or set Notifications to Block for it in Project B's settings.
Once no site is left, Project B stops connecting.

If a site sends three messages in a row and shows you nothing, Project B tells you. Click that
notification to open the site's settings.
