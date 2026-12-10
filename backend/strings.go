package main

// Everything a client reads, in Tunisian Derja. Review it here.
var text = struct {
	Title, Offer, Name, Phone, PhoneHint, Submit, Welcome, Done  string
	BadName, BadPhone, Taken, RateLimited, NoShop, ServerProblem string
}{
	Title:         "كارت الفيديليتي",
	Offer:         "بعد %d حجامات، الحجامة الي بعدها بلاش!",
	Name:          "إسمك",
	Phone:         "نومرو تليفونك",
	PhoneHint:     "20 123 456",
	Submit:        "هاتلي الكارت",
	Welcome:       "مرحبا بيك %s!",
	Done:          "تسجلت، والكارت متاعك حاضر.",
	BadName:       "اكتب إسمك (موش أكثر من 60 حرف).",
	BadPhone:      "النومرو لازم يكون فيه 8 أرقام.",
	Taken:         "النومرو هذا مسجل من قبل. قول للحجام يعاونك.",
	RateLimited:   "برشا محاولات. استنى دقيقة وعاود.",
	NoShop:        "ما لقيناش الصالون هذا.",
	ServerProblem: "صار مشكل. عاود جرب.",
}
