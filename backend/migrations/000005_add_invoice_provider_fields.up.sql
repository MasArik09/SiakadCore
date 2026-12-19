-- Add optional external payment provider fields (e.g., PayMock Studio pay_... ID and hosted checkout_url).
ALTER TABLE invoices
    ADD COLUMN IF NOT EXISTS provider_payment_id VARCHAR(120),
    ADD COLUMN IF NOT EXISTS checkout_url TEXT;

CREATE INDEX IF NOT EXISTS idx_invoices_provider_payment_id
    ON invoices (tenant_id, provider_payment_id)
    WHERE provider_payment_id IS NOT NULL;
