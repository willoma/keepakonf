# Directives

A **directive** is one declaration of expected configuration — the unit
keepakonf checks and applies. In a [group file](../groups.md), each directive
is a YAML map:

- `type:` names the directive type — required;
- the other keys are that type's arguments, resolvable through the
  [defaults cascade](../argument-defaults.md);
- `when:` optionally makes it [conditional](../conditions.md).

`file` is the only directive type implemented in this version. `package` and
`dconf` belong to the schema but error as *not implemented in this version*;
any other type name is an unknown-type error listing the known types.

- [`file`](file.md)
