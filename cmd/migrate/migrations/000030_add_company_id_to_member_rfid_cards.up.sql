-- The member's company (employee) id from the Coop Members file ("Empno",
-- e.g. A-00149), so the Gift Checks page can be searched by it.
ALTER TABLE member_rfid_cards
	ADD COLUMN company_id VARCHAR(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL DEFAULT '' AFTER member_no,
	ADD KEY idx_member_rfid_cards_company (company_id);
