# Fyro Admin Panel: Update Report

Summary of what's new in this update: Gift Checks, a separate Election Token List, and member contact coverage.

## 1. Gift Checks (Membership > Gift Checks)

**Goal:** one gift check claim per member per year, fast at the counter and fully traceable.

- Members show the QR code on their ID. Staff scan it with the Honeywell scanner (it works as a keyboard, so no extra software is needed).
- The panel answers right away: **Claimed**, **Already claimed**, **Not eligible** or **Unknown code**.
- If a QR code won't scan, staff can mark the claim by hand.
- Only **regular and associate** members with an open ledger account can claim. Other types show as "Can't claim", with the reason.
- **Test mode** lets staff check the scanner before the line starts. It claims nothing.
- Tabs: All, Claimed, Unclaimed, Can't claim, No QR code. Search by member number or name.
- **No QR code tab:** about 1,800 members (mostly dormant accounts) have an ID that can't be scanned. The list can be exported.
- Two counters can't claim the same member, because the database allows one claim per member per year.
- **Show QR code** displays a member's QR on screen. Every view is logged.

## 2. Gift Check Controller (Membership > Gift Check Controller)

- **Period switch:** an admin turns the gift check period on or off with their own password.
  - While it's on, eligible members see **Claim Your Gift Check** on their member-site dashboard. It shows their QR code for the branch staff, and nothing is claimed online.
  - After staff scan it, the dashboard changes to **Gift Check Claimed** by itself.
- **Live counts:** claimed, unclaimed, ineligible and no QR code.
- **Excel export:** every member in a tab, with status, who claimed, when and how (scan or by hand). About 13,000 members export in under a second.
- **Reset:** after the period ends, an admin clears all claims. It needs a password and is logged.
- **Audit log page:** claims, undos, blocked attempts, resets, switch changes and QR views.

## 3. Election Token List (Election > Token List)

- Token amounts (attendance, complete survey, lucky pick prize) are now a **separate upload** from the voters' master list.
- Uploading tokens never changes who can vote. A member can receive tokens without being a voter.
- Each upload is logged (file, count, who, when) and audited.
- The member portal's **Claim Your Token** button reads from this list.
- Tokens already uploaded were copied across automatically, so nothing was lost.

## 4. Member Contact Coverage

**Why it matters:** SMS and email blasts, notices and election announcements only reach members who have a mobile number or an email on file. Members with neither are skipped and counted as "no contact".

| Contact status | All portal members | Voting members (election) |
|---|---|---|
| No email | ___ | ___ |
| No mobile number | ___ | ___ |
| **No email and no mobile** | **___** | **___** |
| Total | ___ | ___ |

**Election system:** members must keep their mobile number and email up to date before the election. Voting members are the priority group.

**Action plan**
1. Export the voting members with no contact details.
2. Branches follow up with these members and collect their mobile and email.
3. Staff update them on the Portal page (every change is audited).
4. Re-run the count before the election period starts.

<details>
<summary>SQL used for the counts</summary>

All portal members:

```sql
SELECT
  SUM(COALESCE(TRIM(email), '') = '')                                            AS no_email,
  SUM(COALESCE(TRIM(mobile_number), '') = '')                                    AS no_mobile,
  SUM(COALESCE(TRIM(email), '') = '' AND COALESCE(TRIM(mobile_number), '') = '') AS no_email_and_no_mobile,
  COUNT(*)                                                                       AS total_members
FROM users
WHERE status <> 'deleted';
```

Voting members only:

```sql
SELECT
  COUNT(*)                                                                            AS voting_members,
  SUM(COALESCE(TRIM(u.email), '') = '')                                               AS no_email,
  SUM(COALESCE(TRIM(u.mobile_number), '') = '')                                       AS no_mobile,
  SUM(COALESCE(TRIM(u.email), '') = '' AND COALESCE(TRIM(u.mobile_number), '') = '') AS no_email_and_no_mobile
FROM voter_master_list m
JOIN users u ON u.id = m.user_id
WHERE m.category = 'voting'
  AND u.status <> 'deleted';
```

</details>

## 5. Security and Accountability

- **Role-based access:** each action has its own permission.
  - Staff can view and claim.
  - Supervisors can undo a claim.
  - Managers can see the controller.
  - Reset and the on/off switch are for admins only, unless granted by hand.
- **Password re-entry** is required for turning the period on or off and for resetting claims. Five wrong attempts in 15 minutes lock the account and IP.
- **Full audit log:** every claim, undo, reset, switch change and QR view is recorded with who did it and when. Blocked attempts are recorded too.

## 6. Next Steps

- Load the old site's QR code data (`member_qr_code`) into each environment. Until then the Gift Checks list is empty.
- Run the new database migrations (25 to 27) on each environment.
- Try the scanner at a branch before the live period, using test mode.
- Confirm which member types should be eligible for gift checks. Widening it is a one-line change.
- Fill in the contact coverage numbers (section 4) and start the follow-up with branches.
