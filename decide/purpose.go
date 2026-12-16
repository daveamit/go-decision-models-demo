package decide

// PurposeQuestion asks what a loan request is for. Every option carries a description, and
// "unclear" is a real option so the model is not forced to guess.
func PurposeQuestion() Question {
	return Question{
		Name:         "purpose",
		Kind:         Choice,
		Instructions: "What is the borrower asking for the money to be used for? Answer from what the borrower wrote, not from what is typical.",
		Options: []Option{
			{"debt_consolidation", "Combine several debts or loans into one, or pay off existing loans"},
			{"credit_card", "Pay off or refinance credit card balances specifically"},
			{"home_improvement", "Repair, renovate or upgrade the borrower's home"},
			{"house", "Buy a house, or the down payment for one"},
			{"car", "Buy or repair a car, truck or motorcycle"},
			{"major_purchase", "Buy a large item such as furniture, electronics or a boat"},
			{"medical", "Medical, dental or hospital costs"},
			{"small_business", "Start, run or equip a business"},
			{"moving", "Moving costs or a rental deposit"},
			{"vacation", "A trip or holiday"},
			{"wedding", "Wedding costs"},
			{"educational", "Tuition or schooling"},
			{"renewable_energy", "Solar panels or other home energy equipment"},
			{"other", "A stated purpose that fits none of the above"},
			{Unclear, "The text does not say what the money is for"},
		},
	}
}

// HardshipQuestion is a yes/no example: only a clear yes or a clear no is acted on.
func HardshipQuestion() Question {
	return Question{
		Name:         "is_hardship",
		Kind:         YesNo,
		Instructions: "Does the borrower say they recently lost a job or income?",
	}
}

// DefaultPolicy has one rule per question. A wrong purpose label is cheap, so its bar is lower
// than it would be for anything that moves money.
func DefaultPolicy() Policy {
	return Policy{
		"purpose":     {MinProb: 0.60, MinMargin: 0.30},
		"is_hardship": {YesAbove: 0.70, NoBelow: 0.30},
	}
}
