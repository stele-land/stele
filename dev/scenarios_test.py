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
    def run_watched_page(self, sampled, window):
        wallet = mock.Mock()
        wallet.call.side_effect = [created(window), ([], "")]
        wallet.submit.return_value = ([{"type": "ReceiptCertified",
                                        "attrs": [{"key": "windowStart", "value": str(window)}]}], "")
        schedule = scenarios.Schedule()
        reserved = []
        schedule.reserve = lambda start, end: reserved.append((start, end)) or (start, end)
        schedule.release = mock.Mock()
        wait_call = mock.Mock(return_value={})
        with mock.patch.multiple(scenarios, qint=mock.Mock(return_value=5), set_fixture=mock.Mock(),
                                 block_time=mock.Mock(return_value=sampled), log=mock.Mock(),
                                 wait_call=wait_call), \
                mock.patch.object(scenarios.time, "time", return_value=sampled):
            result = scenarios.watched_page(wallet, schedule, "modified", "text", lambda path: None, "Label")
            self.assertEqual(wait_call.call_args.kwargs["window"], window)
        return result, reserved

    def test_transaction_after_a_window_boundary(self):
        # The block sampled before CreateWatchlist is 2 s before the hour; the
        # transaction lands after it, so the list starts one window later.
        (_, _, _, next_check), reserved = self.run_watched_page(HOUR - 2, HOUR + 300)
        self.assertEqual(next_check, HOUR + 3600)
        self.assertGreaterEqual(reserved[0][1], HOUR + 300 + 600)
        self.assertEqual(reserved[1], (HOUR + 3600 - 30, HOUR + 3600 + 1260))

    def test_transaction_in_the_sampled_window(self):
        (_, _, _, next_check), reserved = self.run_watched_page(HOUR - 2, HOUR)
        self.assertEqual(next_check, HOUR + 3600)
        self.assertEqual(reserved[1], (HOUR + 3600 - 30, HOUR + 3600 + 1260))

    def test_a_window_before_the_sampled_block_fails(self):
        with self.assertRaises(scenarios.ScenarioError):
            self.run_watched_page(HOUR + 10, HOUR)


class NextListCheckTest(unittest.TestCase):
    def test_next_check(self):
        self.assertEqual(scenarios.next_list_check(HOUR, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 300, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 3300, 60), HOUR + 3600)
        self.assertEqual(scenarios.next_list_check(HOUR + 300, 5), HOUR + 600)


if __name__ == "__main__":
    unittest.main()
