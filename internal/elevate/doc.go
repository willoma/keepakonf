// Package elevate holds the shared elevation layer: the gob message
// protocol, system operations and verdicts. internal/elevate/client is the
// unprivileged parent side (front-end probing, helper spawning, System);
// internal/elevate/server is the privileged helper side (`--system-helper`).
package elevate
