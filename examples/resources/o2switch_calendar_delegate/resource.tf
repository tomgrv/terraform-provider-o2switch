resource "o2switch_calendar_delegate" "shared" {
  delegator = "calendar-owner@example.com"
  delegatee = "calendar-user@example.com"
  readonly  = true
}
