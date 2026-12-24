package main

import "fmt"

// Everything a client reads, in Tunisian Derja. Review it here.
var text = struct {
	Title, Offer, Name, Phone, PhoneHint, Submit, Welcome                            string
	BadName, BadPhone, Taken, RateLimited, NoShop, ServerProblem                     string
	RemindMe, Privacy, ShowQR, KeepLink, QRAlt, NoCard, WalletProblem                string
	AddToWallet, Stamps, StatusHeader, RewardReady, OneLeft, TwoLeft, Left, Reminder string
}{
	Title:         "كارت الفيديليتي",
	Offer:         "بعد %d حجامات، الحجامة الي بعدها بلاش!",
	Name:          "إسمك",
	Phone:         "نومرو تليفونك",
	PhoneHint:     "20 123 456",
	Submit:        "هاتلي الكارت",
	Welcome:       "مرحبا بيك %s!",
	RemindMe:      "ابعثولي ميساج كي نطول ما جيتش.",
	Privacy:       "إسمك ونومروك نستعملوهم كان للكارت متاعك. تحب تفسخهم؟ قول للحجام.",
	BadName:       "اكتب إسمك (موش أكثر من 60 حرف).",
	BadPhone:      "النومرو لازم يكون فيه 8 أرقام.",
	Taken:         "النومرو هذا مسجل من قبل. قول للحجام يعاونك.",
	RateLimited:   "برشا محاولات. استنى دقيقة وعاود.",
	NoShop:        "ما لقيناش الصالون هذا.",
	ServerProblem: "صار مشكل. عاود جرب.",

	// On the card page
	ShowQR:        "وري الكود هذا للحجام كل ما تجي.",
	KeepLink:      "خلي الصفحة هاذي عندك: صورها ولا زيدها للشاشة متاع تليفونك.",
	QRAlt:         "الكود متاع الكارت",
	NoCard:        "ما لقيناش الكارت هاذي. قول للحجام يعاونك.",
	WalletProblem: "Google Wallet ما يخدمش توا. الكارت متاعك هوني، استعملها عادي.",

	// On the Google Wallet card
	AddToWallet:  "زيد الكارت في Google Wallet",
	Stamps:       "الأختام",
	StatusHeader: "وين وصلت",
	RewardReady:  "الحجامة الجاية بلاش!",
	OneLeft:      "باقيلك حجامة وحدة وتربح حجامة بلاش",
	TwoLeft:      "باقيلك زوز حجامات وتربح حجامة بلاش",
	Left:         "باقيلك %d حجامات وتربح حجامة بلاش",
	Reminder:     "توحشناك! وقتاش نرنجو راسك؟",
}

// remaining says how many haircuts are left before the free one.
func remaining(n int) string {
	switch {
	case n <= 0:
		return text.RewardReady
	case n == 1:
		return text.OneLeft
	case n == 2:
		return text.TwoLeft
	}
	return fmt.Sprintf(text.Left, n)
}
