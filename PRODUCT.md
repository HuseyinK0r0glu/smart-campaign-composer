# Product

<!-- impeccable:product-schema 1 -->

> Source: the case text and the evaluation email. No user interviews were done; lines marked (assumption) are inferred from the brief.

## Platform

web

## Stack
React + TypeScript + Vite (the user's decision). Go backend.

## Users
A marketer preparing a campaign. Not technical, works on a desktop (assumption), and approves an irreversible action that reaches thousands of people.

## Product Purpose
Turns a campaign request written in natural language into an audience and SMS/email copy, puts it up for human approval, sends it and shows the result live. Success: before approving, the marketer knows exactly who will receive what.

## Positioning
The AI proposes, the backend validates, a person decides. The consent filter sits where the AI cannot reach it.

## Operating Context
Writing the brief, checking the audience and copy, editing, approving, following delivery live.

## Capabilities and Constraints
SMS up to 160 characters, email subject up to 80. At most 100 messages per second per channel. Personalization: first_name, last_name, city. Copy in one language or in each recipient's, optionally as an A/B test, sent now or at a chosen time. Recipients are fake; no real person is ever messaged.

## Brand Commitments
Fonts and colours of the Insider One site (the user's decision): Red Hat Display, Figtree, #261A28, #EFEBE4, #F4482B, #50E9C3. The logo is not used.

## Product Principles
- Numbers and content are clearly visible before an irreversible action.
- The AI's interpretation is not hidden: the rule, assumptions and unmet requests are shown.
- An error message states the problem and the way out.
- The mock and the real model are never confused.

## Accessibility & Inclusion
Targets WCAG 2.2 AA; status is not conveyed by colour alone.
