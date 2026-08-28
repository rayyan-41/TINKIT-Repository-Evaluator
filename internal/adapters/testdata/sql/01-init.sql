-- Test fixture derived from a sample database schema for AVAL AI
-- Reconciliation Engine; included here to exercise the DDL parser against
-- real-world SQL. See internal/adapters/sql_ddl_test.go for the assertions.
-- AVAL AI Reconciliation Engine - Database Initialization
CREATE EXTENSION IF NOT EXISTS vector;

-- 1. Standardized Ledger Transactions
CREATE TABLE standardized_ledger (
    transaction_id UUID PRIMARY KEY,
    value_date DATE NOT NULL,
    amount DECIMAL(19, 4) NOT NULL,
    narrative TEXT,
    transaction_type VARCHAR(20),
    source_dataset_id UUID,
    embedding vector(768)
);

-- 2. Standardized Bank Transactions
CREATE TABLE standardized_bank (
    transaction_id UUID PRIMARY KEY,
    value_date DATE NOT NULL,
    amount DECIMAL(19, 4) NOT NULL,
    narrative TEXT,
    transaction_type VARCHAR(20),
    source_dataset_id UUID,
    embedding vector(768)
);

-- 3. Match Hypotheses
CREATE TABLE match_hypotheses (
    hypothesis_id UUID PRIMARY KEY,
    ledger_id UUID REFERENCES standardized_ledger(transaction_id),
    bank_id UUID REFERENCES standardized_bank(transaction_id),
    confidence_score DOUBLE PRECISION,
    match_type VARCHAR(30),
    status VARCHAR(20),
    justification TEXT
);

-- 4. Finalized Reconciliation Records
CREATE TABLE reconciliation_records (
    record_id UUID PRIMARY KEY,
    hypothesis_id UUID REFERENCES match_hypotheses(hypothesis_id),
    confirming_user_id UUID,
    reconciled_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- 5. System Users
CREATE TABLE app_user (
    user_id UUID PRIMARY KEY,
    full_name VARCHAR(100),
    cnic VARCHAR(20),
    username VARCHAR(50) UNIQUE NOT NULL,
    role VARCHAR(20) NOT NULL,
    location VARCHAR(50),
    password_hash VARCHAR(255) NOT NULL DEFAULT ''
);

-- 6. Client Organizations
CREATE TABLE client_organization (
    org_id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL
);

-- 7. Reconciliation Workspaces
CREATE TABLE reconciliation_workspace (
    workspace_id UUID PRIMARY KEY,
    org_id UUID REFERENCES client_organization(org_id),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    status VARCHAR(20) NOT NULL
);

-- 8. Financial Datasets
CREATE TABLE financial_dataset (
    dataset_id UUID PRIMARY KEY,
    workspace_id UUID REFERENCES reconciliation_workspace(workspace_id),
    file_path TEXT NOT NULL,
    source_type VARCHAR(30) NOT NULL,
    status VARCHAR(20) NOT NULL,
    import_date DATE DEFAULT CURRENT_DATE
);

-- 9. Raw Transactions
CREATE TABLE raw_transactions (
    transaction_id UUID PRIMARY KEY,
    raw_date VARCHAR(50),
    raw_amount VARCHAR(50),
    narrative TEXT,
    transaction_type VARCHAR(20),
    source_dataset_id UUID REFERENCES financial_dataset(dataset_id)
);

-- Issue 5 Fix: Seed stable system user for auto-reconciliation audit trail
INSERT INTO app_user (user_id, full_name, cnic, username, role, location, password_hash)
VALUES ('00000000-0000-0000-0000-000000000001',
        'System (Auto-Reconcile)', '00000-0000000-0',
        'system_auto', 'ADMIN', 'System', 'N/A')
ON CONFLICT DO NOTHING;

-- 10. Unresolvable Records (UC8/UC9 Disposition Flow)
CREATE TABLE IF NOT EXISTS unresolvable_records (
    record_id        UUID PRIMARY KEY,
    transaction_id   UUID NOT NULL,
    transaction_side VARCHAR(10)  NOT NULL,   -- 'BANK' or 'LEDGER'
    reason_code      VARCHAR(30)  NOT NULL,   -- UnresolvableReason enum value
    audit_note       TEXT         NOT NULL,
    sealed_by        UUID REFERENCES app_user(user_id),
    sealed_at        TIMESTAMP    DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_unresolvable_tx ON unresolvable_records(transaction_id);
