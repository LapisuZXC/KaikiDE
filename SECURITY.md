# Security policy

## Supported versions

KaikiDE has not had a stable release yet. Security fixes go to the `main` branch and the latest tagged release.

## Reporting a vulnerability

**Do not open a public issue.** Report privately through GitHub: on the repository page, open **Security → Report a vulnerability**.

Please include:

- what is affected (for example `kaikid`, `kaiki deploy`, theme or pack import);
- steps to reproduce, or a proof of concept;
- the impact you expect, for example code execution, file overwrite outside the target directory, or exposure of local data.

You will get an acknowledgement within 7 days. Once a fix is released, the report is disclosed together with the fix.

## Scope

In scope:

- **The `kaiki.sock` daemon socket.** It is intended to be reachable only by the owning user.
- **Theme and pack archive import.** This covers path traversal, symlinks and unexpected file writes.
- **`kaiki deploy` and `kaiki pack apply`.** This covers writes outside the documented paths and snapshot or rollback bypasses.
- **Templates and `targets.json`** that could run commands the user did not configure.

Out of scope: vulnerabilities in third-party tools KaikiDE configures, such as Hyprland, Quickshell or waybar. Report those to the respective projects.
