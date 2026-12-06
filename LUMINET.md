# Luminet dashboard Tailscale patches

The dashboard uses this fork for the embedded tsnet runtime. The patch set
guards completed watchdog probes, coalesces discovery sends during transport
stalls, releases the magicsock locks before writing debug HTTP responses,
and bounds concurrent discovery Pong work.

For dependency updates, fetch the latest stable Tailscale tag and replay the
Luminet commits onto that tag on a new branch named `luminet/vX.Y.Z`. Keep
published branches available for existing Go module versions. Run the
watchdog and magicsock tests before publishing the branch, then update the
dashboard replacement to the published commit and rebuild the dashboard.
