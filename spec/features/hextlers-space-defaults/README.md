---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: Hextlers Space defaults

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-space-defaults?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-space-defaults?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-space-defaults?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-space-defaults?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

A Space admin saves the preferred Hextlers mode and points goal for each mode. Members see those defaults during setup.

## Problem

A group that plays together should only have to choose its usual mode and points goals once.

## Behavior

A member opens setup for a Space and sees Standard with a 10-point goal and Cities & Knights with a 13-point goal until an admin chooses different settings. The admin can change all three values together. The next setup reflects the saved selection. Each game keeps the chosen settings for its lifetime, even when the Space defaults change.

#### REQ: access

Use GET and PUT on `/v0/api4gameboard/spaces/{spaceID}/hextlers` under the Sneat host and require a verified permanent account. Host wiring must supply the stronger identity capability and a Spaceus session authority through `WithSpaceAccess`. The unconfigured backend responds with 503. Invalid credentials give 401. Require active membership in an ordinary shared Space with the Gameboard module enabled for GET and the current admin role for PUT. Check access in the same transaction. Deny missing permission with 403 and avoid sharing settings through caches.

#### REQ: storage

On 2026-12-27 the owner answered “Approve Gameboard Space defaults” to the following question.

> Do you approve saving each Space’s Hextlers defaults on its Gameboard record? Your workspace’s storage rule requires your approval before building this. I suggest `spaces/{spaceID}/ext/gameboard`, for example `hextlers = {mode: "cities-and-knights", standardGoal: 10, citiesAndKnightsGoal: 13}`. Only Space admins edit defaults. Opening setup costs at most one extra read, saving one write plus permission checks, and playing costs no settings reads. The same three fields work for 4 or 100,000 members, with no new collections, indexes or backfill.

Both methods return the object inside `hextlers`. PUT accepts exactly that object as JSON, with mode `standard` or `cities-and-knights` and two integer goals from 4 through 30. Save all three fields together. The last authorized save wins. Both methods read at most one settings document plus the permission checks on Space and user records. Only PUT writes once. Preserve all sibling fields. Return built-in defaults only for a missing document or missing field. Malformed stored values are server errors. Client reads and writes must use the authenticated API. Deny direct Firestore access. Verify that transaction reads for both the Space and the user bypass caches. Remove the admin role immediately before a save and expect a refusal. Before host activation verify effective Firestore read restrictions, identity and authority wiring, and support for transactional field updates with the deployed adapter. The local rules fragment cannot revoke a broader wildcard read grant in an assembled Firebase policy. Check the effective policy against a removed member and a nonmember who shares another Space.

## Acceptance Criteria

### AC: journey

**Given** a Space with Gameboard enabled, **when** a member requests the defaults, an admin saves the preferred mode and targets and the member requests them again, **then** the second response reflects the saved values. A read or refused change creates no data. An update preserves other Gameboard fields. Removing an admin grant denies the next edit.

### AC: validation

**Given** an absent authority, unverified user, disabled module or absent membership, **when** the caller requests settings, **then** no preferences are returned. Reject extra or duplicate keys, partial or malformed objects, unsupported modes, fractional targets and goals outside the accepted range. Fail closed on database errors.

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/feature-specification*
