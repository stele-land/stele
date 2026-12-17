"""Unit tests for dev/scenarios.py that need no stack: python3 -m unittest dev/scenarios_test.py"""

import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import scenarios  # noqa: E402

HOUR = 1796040000  # a multiple of 3600


def created(window):
    attrs = [{"key": "id", "value": "7"}, {"key": "windowStart", "value": str(window)}]
    return [{"type": "CaptureRequested", "attrs": attrs}], "(3 uint64)"


class WatchedPageTest(unittest.TestCase):
    def run_watched_page(self, sampled, window, changed):
        """sampled: block time before CreateWatchlist; window: the window the
        realm starts the list in; changed: when the page changes, after the
        first receipt is certified."""
        clock = {"now": sampled}
        wallet = mock.Mock()
        wallet.call.side_effect = [created(window), ([], "")]
        wallet.submit.return_value = ([{"type": "ReceiptCertified",
                                        "attrs": [{"key": "windowStart", "value": str(window)}]}], "")
        schedule = scenarios.Schedule()
        reserved = []
        released = []
        schedule.reserve = lambda start, end, needed: reserved.append((start, end, needed)) or reserved[-1]
        schedule.release = released.append
        wait_call = mock.Mock(return_value={})
        with mock.patch.multiple(scenarios, qint=mock.Mock(return_value=5), set_fixture=mock.Mock(),
                                 block_time=lambda: clock["now"], log=mock.Mock(), wait_call=wait_call), \
                mock.patch.object(scenarios.time, "time", lambda: clock["now"]):
            result = scenarios.watched_page(wallet, schedule, "modified", "text",
                                            lambda path: clock.update(now=changed), "Label")
            self.assertEqual(wait_call.call_args.kwargs["window"], window)
        self.assertEqual(released, reserved[:2])
        self.assertGreaterEqual(reserved[0][1], reserved[1][1])
        self.assertGreaterEqual(reserved[1][1], reserved[2][1])
        return result, reserved

    def test_transaction_after_a_window_boundary(self):
        # The block sampled before CreateWatchlist is 2 s before the hour; the
        # transaction lands after it, so the list starts one window later.
        (_, _, _, next_check, slot), _ = self.run_watched_page(HOUR - 2, HOUR + 300, HOUR + 310)
        self.assertEqual(next_check, HOUR + 600)
        self.assertEqual(slot, (HOUR + 310, HOUR + 600 + 1260, 3))

    def test_change_in_the_start_window(self):
        (_, _, _, next_check, slot), _ = self.run_watched_page(HOUR - 2, HOUR, HOUR + 30)
        self.assertEqual(next_check, HOUR + 300)
        self.assertEqual(slot, (HOUR + 30, HOUR + 300 + 1260, 3))

    def test_first_receipt_certified_after_the_next_window_opens(self):
        # Witnesses may check HOUR + 300 before the page changes at HOUR + 320,
        # so the change is checked in the window after.
        (_, _, _, next_check, slot), _ = self.run_watched_page(HOUR - 2, HOUR, HOUR + 320)
        self.assertEqual(next_check, HOUR + 600)
        self.assertEqual(slot, (HOUR + 320, HOUR + 600 + 1260, 3))

    def test_the_latest_change_is_covered_from_the_start(self):
        # The first receipt can be certified until 600 s after its window.
        (_, _, _, next_check, slot), reserved = self.run_watched_page(HOUR - 2, HOUR + 300, HOUR + 1199)
        self.assertEqual(next_check, HOUR + 1200)
        self.assertEqual(reserved[1][1], slot[1])

    def test_a_window_before_the_sampled_block_fails(self):
        with self.assertRaises(scenarios.ScenarioError):
            self.run_watched_page(HOUR + 10, HOUR, HOUR + 20)


class ReceiptsBeforeTest(unittest.TestCase):
    def rows(self, *rows):
        return mock.patch.object(scenarios, "receipts", return_value=[
            {"window": str(w), "status": status, "hash": h} for w, status, h in rows])

    def test_keeps_checks_of_the_unchanged_page(self):
        with self.rows((HOUR, "1", "a"), (HOUR + 300, "1", "a"), (HOUR + 600, "1", "b")):
            rows = scenarios.receipts_before(7, {"windowStart": str(HOUR)}, str(HOUR + 600))
        self.assertEqual([r["window"] for r in rows], [str(HOUR), str(HOUR + 300)])

    def test_another_text_before_the_change_fails(self):
        with self.rows((HOUR, "1", "a"), (HOUR + 300, "1", "c"), (HOUR + 600, "1", "b")):
            with self.assertRaises(scenarios.ScenarioError):
                scenarios.receipts_before(7, {"windowStart": str(HOUR)}, str(HOUR + 600))

    def test_a_missing_first_receipt_fails(self):
        with self.rows((HOUR + 300, "1", "a"), (HOUR + 600, "1", "b")):
            with self.assertRaises(scenarios.ScenarioError):
                scenarios.receipts_before(7, {"windowStart": str(HOUR)}, str(HOUR + 600))


class NextListCheckTest(unittest.TestCase):
    def test_next_check(self):
        self.assertEqual(scenarios.next_list_check(HOUR, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 300, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 3300, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 300, 5), HOUR + 600)


if __name__ == "__main__":
    unittest.main()
