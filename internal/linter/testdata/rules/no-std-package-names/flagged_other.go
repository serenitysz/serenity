//go:build linux

/* Two packages have this name, and the message is always about the same one. */
package /* the name */ rand // want `package name "rand" is that of "crypto/rand" in the standard library; use another one`
