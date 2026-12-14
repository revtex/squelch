-- +migrate Up
-- Remove the Web Push key settings. Squelch has no push notifications, so
-- nothing read them, yet an admin config load returned the private key.
DELETE FROM settings
WHERE key IN ('vapidPublicKey', 'vapidPrivateKey');

-- +migrate Down
-- No-op: the rows held no keys anyone used. The seed package would put them
-- back if a push feature reintroduced them.
SELECT 1;
