# Feature 007: Response Subject Normalization

Status: Complete

## Problem

The evaluation notes a likely no-op replacement in response subject handling:

```go
strings.ReplaceAll(text, " ", " ")
```

That expression does not change the string. Even if harmless, it makes the intent unclear.

## Goal

Clarify and test response subject normalization.

## Non-Goals

- Do not redesign subject handling.
- Do not alter Gmail threading semantics beyond safe normalization.

## Proposed Behavior

Response subject generation should:

1. Remove the configured subject match token from the reply subject.
2. Trim leading/trailing whitespace.
3. Collapse repeated internal whitespace if that is the intended behavior.
4. Preserve an existing `Re:` prefix or add one when missing.
5. Avoid producing an empty subject.

Example:

```text
Input:  "[emailgpt]   Please summarize"
Output: "Re: Please summarize"
```

## Acceptance Criteria

- The no-op replacement is removed or replaced with real whitespace normalization.
- Tests cover subject token stripping.
- Tests cover repeated spaces.
- Tests cover existing `Re:` prefixes.
- Tests cover empty-after-stripping fallback behavior.

## Test Plan

- Add unit tests around `safety.ResponseSubject`.
- Run `go test ./internal/safety`.

## Risks

Subject changes can affect Gmail threading. Keep normalization conservative and preserve the original meaningful subject text.
