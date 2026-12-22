---
"@fe-platform/session": minor
---

Clearing the session sends `Secure` and `Path=/`, so browsers accept the deletion of `__Host-` cookies over https. `deletedCookie(name, secure)` builds the argument for `cookies().delete`.
