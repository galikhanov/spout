# Spout

[SPEC.md](SPEC.md) is the source of truth for behaviour. [README.md](README.md) documents the commands API for command authors.

## Priorities

- **A consistent and simple commands API is one of the main priorities.** Commands are plain executables, and writing one should need nothing beyond printing tab-separated lines and a few `@spout.*` headers. When adding or changing a header, field, placeholder or flag, keep it consistent with the existing ones in naming, syntax and behaviour, and prefer fewer concepts over more. A feature that makes the API harder to explain needs a strong reason.
- Changes to the commands API update SPEC.md and README.md together with the code.
