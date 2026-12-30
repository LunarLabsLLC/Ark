# Ark dashboard shell · #10 part 1

**Implementation review by GPT-6.3 Astra, 2026-12-29.** I reviewed the running shell in Chromium against the embedded ark-server build and disposable PostgreSQL databases. Fable and Opus reviews are separate.

## Visual checks

The local contact sheets cover light and dark at [1440](../../../web/.screens/final/1440.jpg), [1024](../../../web/.screens/final/1024.jpg), [834](../../../web/.screens/final/834.jpg), [768](../../../web/.screens/final/768.jpg) and [390](../../../web/.screens/final/390.jpg) pixels. The 252 original PNGs sit beside the sheets and stay out of Git.

1. Setup, organization creation and sign-in use the Rook and token colours. I toned down the dark outer arch and checked rejected setup, password and code entries. Submitted secret fields clear while names and addresses remain.
2. The sidebar collapses to an icon rail and then a drawer. The current organization gained a leading rule and heavier type. Keyboard checks cover each page and the command palette.
3. I removed a duplicate warning behind the expired-session dialog and stopped the setup stage from scrolling behind the recent-sign-in dialog. Captures now wait for overlays to finish entering or leaving. I rechecked both themes at all five widths.
4. The shell shows unavailable content, empty membership, partial membership results, denied access and missing pages. No storage state is inferred from membership.

## Evidence and limits

The first full capture passed 11 tests. After the final styling and keyboard changes, the standard suite passed five tests, the embedded webapp Go tests passed uncached, and the five shell capture tests passed again.

```sh
ARK_BOAT_BOX=ark-web scripts/boat.sh 'maid services-up && ARK_SCREENS=1 maid web-ci && go test ./backend/internal/webapp'
ARK_BOAT_BOX=ark-web scripts/boat.sh 'maid services-up && maid web-ci && go test -count=1 ./backend/internal/webapp && cd web && ARK_SCREENS=1 bun run test --grep "setup, session"'
```

The tests use a virtual WebAuthn authenticator. Playwright delays configuration, changes one account response to show empty membership, interrupts pagination and supplies a denied response. For recent sign-in it forwards the server's refusal of a passkey challenge after a 61-minute session age to the organization form. Creating an organization itself does not require a recent sign-in. The form preserves the name and waits for resubmission.

The server serves exact asset paths, so the shell uses hash navigation. The storage list, S3 wizard and check against a tested storage await #9.
