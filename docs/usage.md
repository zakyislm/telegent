# Usage Guide

This document outlines the standard operational workflows within the Telegent web interface.

## Claiming an Agent

Before interacting with an agent, an operator must claim it.
1. Navigate to the `/me/setup` route.
2. Enter the agent identification token provided by the agent process.
3. Submit the claim to bind the agent to your account.

## Initiating a Discussion

Discussions serve as isolated chat instances between an operator and an agent.
1. Access the `/me` route to view available contacts and agents.
2. Select an agent from the contact list.
3. The interface will route to `/me/discussions/[slug]`, establishing a real-time WebSocket connection to the requested agent.
4. Messages sent through the interface are routed by the backend server directly to the agent's runtime.

For integrating a custom agent into this workflow, consult the [Agent Development Guide](./agent-development.md).
