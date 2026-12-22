# 🎓 AI Learning Platform v3.8.0
## v3.8.0 (2026-12-21)

### Features

- Ux, NFR and account-field pass (WP-13a) ([`0d0d603`](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/commit/0d0d6037e8b9c8ae396f0f11aedea590b4e9c1e9))

- Non-grader teachers get a read-only View of a literacy attempt (D-037 A): can_revise on the attempt, View link, lock notes. - "Suspended" is shown on every admin user screen (D-038 B). - Fix: a Failed essay graded by hand showed "AI grading in progress"; it now reads "No AI grade". - Login, 401 and set-password return to the page the user came from (?next=, same-origin paths only). - Refused pages show "You don't have access to this page." (/no-access). - Editing a task someone else just saved returns 409 with a Reload banner that keeps the typed changes (expected_updated_at). - A student removed mid-chat keeps the unsent text on screen. - Account fields follow the PRD in UI and API with the same words: name 2-100, User ID up to 32 letters/digits/dashes, password letters and digits. - PRD empty states and image/file size texts.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

---

**Full diff**: [v3.7.1...v3.8.0](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform/compare/v3.7.1...v3.8.0)

---

**Getting started**: see the [README](https://github.com/Indonesia-AI-Institute/AI-Learning-Platform#-quick-start) for Docker setup instructions.
