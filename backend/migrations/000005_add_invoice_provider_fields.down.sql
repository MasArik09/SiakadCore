DROP INDEX IF EXISTS idx_invoices_provider_payment_id;
ALTER TABLE invoices
    DROP COLUMN IF EXISTS checkout_url,
    DROP COLUMN IF EXISTS provider_payment_id;
