## Summary
Briefly describe what changed and why.

## Checklist
- [ ] `cd server && go vet ./... && go build ./... && go test ./...` passes
- [ ] `node --test packages/sdk/test/*.test.mjs packages/mcp/test/*.test.mjs` passes
- [ ] `cd web && npx tsc --noEmit` passes
- [ ] No secrets, `.env` files, or `.db` files included
- [ ] Docs / `web/public/SKILL.md` updated if API or protocol changed
