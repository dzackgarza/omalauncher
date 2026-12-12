# Spec Kit setup

The project uses the installed Specify CLI (version recorded in
[`init-options.json`](init-options.json)) and the shared native
`owner-sdd` workflow. Feature specifications and the project configuration,
templates and constitution are versioned. The CLI-installed shell and
Python executables in `scripts/bash/` are generated tool dependencies,
not Omalauncher source. Keep them installed locally and unmodified.

For a new checkout, use the matching installed CLI (1.4.4 at initialization):

```sh
specify init --here --force --non-interactive --script sh \
  --integration generic --integration-options='--commands-dir .specify/commands' \
  --ignore-agent-tools
```

This uses the CLI's bundled scripts; it is not an application build step.
Preserve the committed feature files, constitution and configuration when
refreshing the local installation. Select the feature directory through
the normal Spec Kit feature pointer, then use the shared native workflow.
The existing application CI and comment-policy test remain unchanged.
