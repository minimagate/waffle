# Turn

One input in; the agent works until it stops calling tools.

## Steps

1. Append the input to the [session](session.md).
2. If the path is over the compaction threshold, compact first.
3. Build the request: the agent's prompt, the path since the last compaction, the agent's tool schemas.
4. Stream from the [model](model.md), emitting deltas as [events](client.md).
5. For each tool call: ask the [guard](guard.md). Allowed calls run, reads in parallel and the rest alone in order; a blocked call's result is the guard's reason. Append everything.
6. Before the next model call, deliver queued steering messages and finished background commands.
7. If the reply called tools, go to 2. Otherwise the turn ends; a queued follow-up starts the next one.

One `context.Context` per turn: cancelling it stops the stream and every running tool. A background command finishing while waffle is idle starts a turn.

## Compaction

Over the threshold, the compaction model summarises the path except the last few turns, and the summary is appended as a `compaction` entry. The threshold is capped at 80% of the current model's context. `/compact` does it on demand.

## Queue

- **Steering:** sent while a turn runs; goes in at step 6.
- **Follow-up:** sent while a turn runs; starts a new turn after this one.

## Usage

Tokens in, tokens out and spend add up per session from the model's usage and the model facts, and go out as events while streaming.

## Config

`[compact]`.
