# Pull Request

## Summary

Describe the user-visible change and why it is needed.

## Verification

- [ ] `gofmt` produces no changes
- [ ] `go vet ./...` passes
- [ ] `go test -race ./...` passes
- [ ] `bash -n scripts/install.sh` passes
- [ ] User-facing English and Chinese documentation is updated

## Safety

- [ ] No credentials, cookies, personal information, or private endpoints are included
- [ ] New provider checks use public, low-impact endpoints
- [ ] Metrics and configuration compatibility have been considered
