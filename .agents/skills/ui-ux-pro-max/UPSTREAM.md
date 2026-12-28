# UI UX Pro Max

Project-local Codex installation. Source [Next Level Builder](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill/tree/336a501bafa5d34c3d91f39b45d35636d410252b/.claude/skills/ui-ux-pro-max), MIT. The full skill directory and upstream LICENSE were copied into the Codex location specified by the upstream codex.json platform definition. No global configuration is needed.

From the repository root, verify the bundled data and scripts with

```sh
python3 -B .agents/skills/ui-ux-pro-max/scripts/search.py "data dense dashboard" --domain style -n 1
python3 -B .agents/skills/ui-ux-pro-max/scripts/search.py "focus not obscured" --domain ux -n 1
```

Review the returned category and platform before adopting suggestions. For Demiurge, keep only guidance applicable to a product exploration tool.
