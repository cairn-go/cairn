# A permission needs its ancestors

A permission is effective only when it and all its ancestors are granted, to the user or to any of their roles, combined. The server keeps grants consistent: granting a permission grants its ancestors, and revoking it revokes its descendants. The aim is to stay close to ABP, whose permissions dialog ticks the parents of a permission and unticks its children.

## Consequences

Cairn applies on the server what ABP applies only in that dialog: ABP's own check looks at the named permission alone. So the result is the same for whoever uses the dialog, and it also holds for grants made through the API.
