DROP TRIGGER IF EXISTS trg_ledger_entries_immutable ON ledger_entries;
DROP TABLE IF EXISTS ledger_entries;
DROP TABLE IF EXISTS invoices;
DROP FUNCTION IF EXISTS prevent_append_only_mutation();
