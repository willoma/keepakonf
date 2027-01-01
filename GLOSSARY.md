# Keepakonf

Vocabulary for keepakonf, a machine-configuration daemon that compares a machine's **Expected configuration** with its live state, reports **Drift**, and corrects that drift under administrator control.

## Language

### Configuration

**Expected configuration**:
The administrator-declared description of how a machine should be configured.
_Avoid_: desired state

**Expected tree**:
The file-authoritative portion of the **Expected configuration** intended to be shared across machines: **Group** declarations, shared metadata and **Payload** files.
_Avoid_: profile, source dir

**Machine policy**:
The machine-local configuration that controls local enforcement and adapts the shared **Expected configuration** to one machine. It never becomes part of the **Expected tree**.
_Avoid_: local config, daemon config

**Configuration repository**:
The versioned repository through which machines replicate an **Expected tree**. Write access to the **Configuration repository** is machine-administrator equivalence.
_Avoid_: config source, config repo

**Directive**:
A single typed declaration inside a **Group** — the atomic unit of the **Expected configuration**.
_Avoid_: task, module, statement, command, item

**Argument**:
A named input of a **Directive**. An **Argument** may be declared on the directive or inherited from a broader configuration scope, with inner scopes winning over outer scopes.
_Avoid_: parameter, variable, flag

**Group**:
A named unit of **Expected configuration** — the unit of selection, ordering, dependency and reporting.
_Avoid_: section, profile

**Group identifier**:
The stable machine-facing name of a **Group**, used in dependencies, client selection and references.
_Avoid_: slug, key

**Display title**:
The optional human-facing title of a **Group**. A **Display title** is presentation, not identity.
_Avoid_: label, caption

**Payload**:
File bytes belonging to the **Expected tree** and referenced by a **Directive** rather than written inline.
_Avoid_: attachment, blob

### Runtime authority

**Machine daemon**:
The root-owned service that interprets the **Expected configuration**, observes the machine, owns mutation and serves the **Control plane**.
_Avoid_: agent, privileged service, server

**Control plane**:
The local boundary through which first-party clients observe and control the **Machine daemon**. **Control plane** access is administrator authorization and is root-equivalent.
_Avoid_: API, IPC, remote interface

**Administrator**:
A person or process authorized to use the **Control plane** and therefore control machine conformance.
_Avoid_: operator, user

**Target user**:
An account whose files or settings may be managed by the **Machine daemon** without that account having **Control plane** authority.
_Avoid_: managed user, subject

**Apply**:
The act of resolving **Drift** by changing the live machine toward the **Expected configuration**.
_Avoid_: enforce, remediate

**Apply job**:
A **Machine daemon**-owned execution of live-machine mutation, independent of the client connection that requested it.
_Avoid_: run, task, transaction

**Continuous conformance**:
The ongoing comparison of the live machine with the active **Expected configuration**. It is continuous operation, not a promise of instant correction.
_Avoid_: enforcement loop, realtime conformance

**Auto-heal**:
The machine-local enforcement policy that performs **Apply** automatically when **Drift** is detected.
_Avoid_: automatic remediation, self-healing

**Adoption**:
The act of resolving **Drift** by changing the **Expected configuration** toward the live machine. **Adoption** is the opposite direction from **Apply**.
_Avoid_: import, assimilation

### Resources and outcomes

**Scope**:
Which part of the machine a change applies to — machine-wide state or state belonging to a **Target user**. User **Scope** never means merely “the invoking user.”
_Avoid_: context, domain

**File ownership**:
The user and group identity a **Managed file** must have. **File ownership** is distinct from the **Target user** whose scope locates the file.
_Avoid_: file owner

**Machine context**:
The facts about a machine used to decide whether a **Conditional directive** applies.
_Avoid_: environment, facts

**Managed file**:
A file keepakonf is responsible for, either as a **Full copy** or through a **Partial edit**.

**Full copy**:
A **Managed file** whose entire contents keepakonf owns and places verbatim.
_Avoid_: symlinked file

**Partial edit**:
A **Managed file** where keepakonf ensures specific content — keys, entries or lines — while the rest of the file belongs to the system.
_Avoid_: patch, template

**Drift**:
A directionless difference between the **Expected configuration** and the live machine.
_Avoid_: divergence, inconsistency

**Backend**:
The resource-family-specific mechanism through which keepakonf understands or changes one kind of machine state.
_Avoid_: provider, driver, module

**Conditional directive**:
A **Directive** or **Group** whose applicability depends on **Machine context** rather than applying unconditionally.
_Avoid_: selector, filter

**Reaction directive**:
A typed declaration of an action required because an associated resource changed. A **Reaction directive** is not a general-purpose command and has no independent desired end state.
_Avoid_: hook, exec, script

**Residue**:
Machine state left behind after its **Directive** is removed from the **Expected configuration**. **Residue** is outside keepakonf's responsibility unless a new directive declares it.
_Avoid_: leftovers, orphans, stale state

### Legacy migration vocabulary

These terms describe the pre-daemon implementation while it is being removed. They are not part of the target architecture.

**Config directory**:
The legacy per-account directory from which the pre-daemon implementation loaded the **Expected configuration**. The target architecture replaces it with the split between **Expected tree** and **Machine policy**.
_Avoid_: profile, source dir

**System helper**:
The legacy short-lived privileged process that performed **Scope**-dependent work for an unprivileged client.
_Avoid_: daemon, agent

**Elevation front-end**:
A legacy external mechanism used to start the **System helper** with machine-wide privileges.
_Avoid_: privilege escalation tool

**Passwordless grant**:
A legacy machine-local authorization that exempted an account from authenticating when starting the **System helper**. The target architecture has no equivalent.
_Avoid_: exemption, trust entry
