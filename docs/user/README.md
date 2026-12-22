# keepakonf

keepakonf applies the **expected configuration** you declare to your Linux
system, and reports **drift** — changes made to the live system outside
keepakonf. You write the expected configuration as YAML files in one
[config directory](config-directory.md); keepakonf checks the system against
it and, when asked, makes the system conform.

This manual documents keepakonf as of version 0.0.2. What is implemented so
far is deliberately small: a single directive type,
[`file`](directives/file.md), managing files under your home directory.
System scope and the other directive types are part of the design but not
implemented yet — declaring them fails loudly rather than being silently
ignored.
