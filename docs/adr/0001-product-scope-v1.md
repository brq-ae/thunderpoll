# ADR-0001: Product direction and version one scope

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner

## Context
An open-source, self-hosted app for live polls, quizzes and audience questions that anyone can deploy as a container. It must be easy to use, look great, and have no artificial limits. Uses include webinars, classrooms, workplaces and talks.

## Decision
- Runs as a container and copes with at least 200 to 300 participants at once.
- Priorities, in order: (1) UI and UX, (2) speed, (3) reliability, (4) security, (5) accessibility. The order settles trade-offs, but security and accessibility each have a minimum standard that cannot be traded away.
- Design follows Apple's principles without copying Apple's assets.
- Participants are anonymous. They join with no account and get a generated alias they can change.
- Quizzes are in version one: timer, speed scoring, leaderboard, podium, sound, images; single, multiple, true/false and typed answers.
- Webinars are supported with a join link and a clean view for screen sharing. No plugins.
- English and Arabic, including right-to-left layouts, from day one.
- Later stages: slide upload, team quizzes, video in quizzes.

## Not yet agreed
Detailed poll, Q&A, moderation, branding and export features; stack; licence; product name.
