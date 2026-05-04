"""
Demo AI agent that updates HubSpot deal stages via AgentExec.

Usage:
    python agent.py <user_id> "Move deal 12345 to closed-won"

The agent has exactly one tool: update_deal_stage. The Anthropic-assigned
tool_use.id is reused as the AgentExec idempotency_key — same call, same key,
which is the property AgentExec is built to leverage.
"""

import json
import os
import sys

import anthropic
import requests
from dotenv import load_dotenv

MODEL = "claude-opus-4-7"

TOOLS = [
    {
        "name": "update_deal_stage",
        "description": (
            "Update the stage of a HubSpot deal. Use this when the user asks "
            "to move a deal forward, mark it won/lost, or otherwise change "
            "its pipeline status."
        ),
        "input_schema": {
            "type": "object",
            "properties": {
                "deal_id": {
                    "type": "string",
                    "description": "The HubSpot deal ID (numeric string).",
                },
                "stage": {
                    "type": "string",
                    "description": (
                        "The internal HubSpot dealstage value, e.g. "
                        "'closedwon', 'closedlost', 'qualifiedtobuy', "
                        "'presentationscheduled'."
                    ),
                },
            },
            "required": ["deal_id", "stage"],
        },
    }
]

SYSTEM = (
    "You are a CRM assistant. When the user asks you to change a HubSpot deal's "
    "status, call the update_deal_stage tool exactly once with the correct "
    "deal_id and stage. After the tool returns, briefly confirm what happened "
    "in one sentence. Do not invent deal IDs — if the user did not provide one, "
    "ask for it."
)


def call_agentexec(user_id: str, idempotency_key: str, tool_input: dict) -> dict:
    """POST the tool call to AgentExec and return the parsed response."""
    url = os.environ["AGENTEXEC_URL"].rstrip("/") + "/v1/execute"
    payload = {
        "user_id": user_id,
        "idempotency_key": idempotency_key,
        "action": "update_deal_stage",
        "data": tool_input,
    }
    print(f"\n→ AgentExec POST {url}")
    print(f"  idempotency_key: {idempotency_key}")
    print(f"  data: {tool_input}")
    resp = requests.post(url, json=payload, timeout=60)
    body = resp.json()
    print(f"← {resp.status_code}: {json.dumps(body, indent=2)}")
    return body


def run(user_id: str, user_message: str) -> None:
    client = anthropic.Anthropic()

    messages = [{"role": "user", "content": user_message}]

    while True:
        response = client.messages.create(
            model=MODEL,
            max_tokens=4096,
            thinking={"type": "adaptive"},
            system=[
                {
                    "type": "text",
                    "text": SYSTEM,
                    "cache_control": {"type": "ephemeral"},
                }
            ],
            tools=TOOLS,
            messages=messages,
        )

        messages.append({"role": "assistant", "content": response.content})

        if response.stop_reason == "end_turn":
            for block in response.content:
                if block.type == "text":
                    print(f"\n[agent] {block.text}")
            return

        if response.stop_reason != "tool_use":
            print(f"\n[unexpected stop_reason: {response.stop_reason}]")
            return

        tool_results = []
        for block in response.content:
            if block.type == "text" and block.text.strip():
                print(f"\n[agent] {block.text}")
            elif block.type == "tool_use":
                print(f"\n[tool_use] {block.name}({block.input})  id={block.id}")

                # The tool_use.id is stable across retries of this exact call,
                # which is exactly what AgentExec's idempotency model wants.
                result = call_agentexec(
                    user_id=user_id,
                    idempotency_key=block.id,
                    tool_input=block.input,
                )

                is_error = result.get("status") == "failed"
                tool_results.append(
                    {
                        "type": "tool_result",
                        "tool_use_id": block.id,
                        "content": json.dumps(result),
                        "is_error": is_error,
                    }
                )

        messages.append({"role": "user", "content": tool_results})


def main() -> None:
    load_dotenv()
    if len(sys.argv) < 3:
        print('usage: python agent.py <user_id> "<message>"', file=sys.stderr)
        sys.exit(1)
    run(user_id=sys.argv[1], user_message=sys.argv[2])


if __name__ == "__main__":
    main()
