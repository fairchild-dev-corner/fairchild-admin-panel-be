-- RFID cards (ID cards read by an RFID reader) and whose they are, uploaded
-- from Membership > GC List (the "Coop Members" Excel file). Scanning a card
-- on the Gift Checks page finds the member here and claims their gift check.
-- Replaced as a whole on every upload, which is logged in
-- member_rfid_card_uploads.
--
-- card_no is the card number as plain digits (no leading zeros) and hex_code
-- the card's bytes as hex without spaces (AC9D081A), both as the file has
-- them. member_no is the badge number as shown (all-digit ones padded to six
-- digits, like the ledgers); a member may have more than one card.
CREATE TABLE IF NOT EXISTS member_rfid_cards (
	id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	card_no     VARCHAR(20)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	hex_code    VARCHAR(20)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	member_no   VARCHAR(50)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	listed_name VARCHAR(255) NOT NULL DEFAULT '',
	created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE KEY uq_member_rfid_cards_card (card_no),
	UNIQUE KEY uq_member_rfid_cards_hex (hex_code),
	KEY idx_member_rfid_cards_member (member_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS member_rfid_card_uploads (
	id                        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	file_name                 VARCHAR(255) NULL,
	card_count                INT NOT NULL,
	uploaded_by_user_panel_id BIGINT UNSIGNED NOT NULL,
	uploaded_by_name          VARCHAR(255) NOT NULL,
	uploaded_at               TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
