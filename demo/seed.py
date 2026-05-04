"""
Seed a demo user + HubSpot integration row.

Reads HUBSPOT_PRIVATE_APP_TOKEN and DEMO_USER_EMAIL from the environment,
upserts a row in `users` and `integrations`, and prints the user_id.
"""

import os
import sys
import uuid

import psycopg
from dotenv import load_dotenv


def main() -> None:
    load_dotenv()

    db_url = os.environ["DATABASE_URL"]
    email = os.environ["DEMO_USER_EMAIL"]
    token = os.environ["HUBSPOT_PRIVATE_APP_TOKEN"]

    with psycopg.connect(db_url, autocommit=True) as conn, conn.cursor() as cur:
        cur.execute(
            """
            INSERT INTO users (id, email)
            VALUES (%s, %s)
            ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
            RETURNING id
            """,
            (uuid.uuid4(), email),
        )
        user_id = cur.fetchone()[0]

        cur.execute(
            """
            INSERT INTO integrations (id, user_id, provider, access_token)
            VALUES (%s, %s, 'hubspot', %s)
            ON CONFLICT (user_id, provider) DO UPDATE
              SET access_token = EXCLUDED.access_token, updated_at = NOW()
            """,
            (uuid.uuid4(), user_id, token),
        )

    print(user_id)


if __name__ == "__main__":
    try:
        main()
    except KeyError as e:
        print(f"missing env var: {e.args[0]}", file=sys.stderr)
        sys.exit(1)
