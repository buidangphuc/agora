"use client";

import { useState } from "react";

import { LoanCalculatorView } from "./LoanCalculatorView";

export function LoanCalculator() {
  const [propertyPrice, setPropertyPrice] = useState<number>(3500000000);
  const [loanPercent, setLoanPercent] = useState<number>(70);
  const [loanYears, setLoanYears] = useState<number>(20);
  const [interestRate, setInterestRate] = useState<number>(7.5);
  const [method, setMethod] = useState<"reducing" | "equal">("reducing");

  return (
    <LoanCalculatorView
      propertyPrice={propertyPrice}
      onPropertyPriceChange={setPropertyPrice}
      loanPercent={loanPercent}
      onLoanPercentChange={setLoanPercent}
      loanYears={loanYears}
      onLoanYearsChange={setLoanYears}
      interestRate={interestRate}
      onInterestRateChange={setInterestRate}
      method={method}
      onMethodChange={setMethod}
    />
  );
}
