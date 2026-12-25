"""Calibration, temperature, PR-AUC and bootstrap helpers against values worked out by hand."""

import math

import numpy as np
import pytest

from datascience.metrics import (
    bootstrap_ci,
    compute_scalar_metrics,
    expected_calibration_error,
    fit_temperature,
    softmax,
)


def two_class(confidences):
    return np.array([[c, 1.0 - c] for c in confidences])


@pytest.mark.parametrize(
    ("confidences", "labels", "expected"),
    [
        pytest.param([0.9] * 4, [0, 0, 0, 1], 0.15, id="one bin"),
        pytest.param([0.9] * 4 + [0.6], [0, 0, 0, 1, 0], 0.20, id="bins weigh by their rows"),
        pytest.param([1.0] * 3, [0, 0, 0], 0.0, id="sure and right"),
        pytest.param([1.0] * 3, [1, 1, 1], 1.0, id="sure and wrong"),
    ],
)
def test_calibration_error_weights_each_bin_by_its_rows(confidences, labels, expected):
    assert expected_calibration_error(two_class(confidences), np.array(labels)) == pytest.approx(expected)


def test_the_fitted_temperature_softens_an_overconfident_model():
    def loss(temperature):
        gap = 10.0 / temperature
        right = math.log1p(math.exp(-gap))
        return (3 * right + (gap + right)) / 4

    logits = np.array([[10.0, 0.0]] * 4)
    temperature = fit_temperature(logits, np.array([0, 0, 0, 1]))
    assert temperature > 1.0
    assert loss(temperature) < loss(1.0)


def test_softmax_of_a_large_logit_has_no_nan():
    assert softmax(np.array([[1000.0, 0.0], [0.0, 0.0]])).tolist() == [[1.0, 0.0], [0.5, 0.5]]


def test_two_class_pr_auc_follows_the_positive_class():
    labels = np.array([0, 0, 1, 1])
    ranked = np.array([[0.9, 0.1], [0.8, 0.2], [0.2, 0.8], [0.1, 0.9]])
    assert compute_scalar_metrics(["pr_auc"], labels, labels, ranked) == {"pr_auc": pytest.approx(1.0)}
    reversed_ranking = compute_scalar_metrics(["pr_auc"], labels, labels, ranked[:, ::-1])
    assert reversed_ranking["pr_auc"] < 0.5


def test_pr_auc_without_probabilities_is_left_out():
    labels = np.array([0, 1])
    assert compute_scalar_metrics(["accuracy", "pr_auc"], labels, labels) == {"accuracy": 1.0}


def test_the_bootstrap_interval_repeats_for_a_seed_and_holds_the_metric():
    def accuracy(y_true, y_pred):
        return float((y_true == y_pred).mean())

    truth = np.zeros(40, dtype=int)
    predicted = np.array([0] * 30 + [1] * 10)
    low, high = bootstrap_ci(accuracy, truth, predicted, n=200, seed=7)
    assert (low, high) == bootstrap_ci(accuracy, truth, predicted, n=200, seed=7)
    assert low < 0.75 < high
