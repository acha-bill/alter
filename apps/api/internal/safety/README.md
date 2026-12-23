# Safety

## Appoint a moderator

There is no screen or API for this on purpose. Someone with database access runs:

```sql
UPDATE profiles SET role = 'moderator', updated_at = now()
WHERE email = 'person@example.com' AND deleted_at IS NULL
RETURNING id, first_name, role;
```

It must return exactly one row. Set `role = 'member'` to withdraw it. Both take effect on the person's next request, with no new sign-in. Locally:

```sh
docker compose exec db psql -U alter alter -c "UPDATE profiles SET role = 'moderator' WHERE email = 'person@example.com' RETURNING id"
```

## What a block does

`Service.Block` runs in one transaction. It takes the contact lock of both people, records the block, ends introductions, closes the chat, cancels plans and reminders, separates shared groups and removes notifications about each other. The blocked person sees what anyone sees when contact ends.

In a shared group the blocker leaves, unless they run it, in which case the other person is removed. Someone who was only invited loses the invitation.

Any transaction that brings two people together must call `chat.LockContact` first and then check `is_blocked`. That is what stops a block and an acceptance from missing each other.

Unblocking allows new introductions. Old ones stay closed.

A block survives the blocked person's account. The erasure moves it to `former_blocks` with a keyed hash of the email (`HASH_KEY`). When that address signs up again, the block is back before the new profile can do anything. The blocker sees "A deleted account" both before and after, under the same id. The hash goes when the blocker unblocks or leaves, when the person returns, or after 12 months.

## Reports

Reports and their moderation history are erased 12 months after filing by the daily `safety.purge` job. A report never shows a moderator who filed it. A moderator cannot act on a report about themselves.
