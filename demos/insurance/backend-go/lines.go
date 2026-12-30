package insurance

import "strings"

// The lines the brain says by itself, in every language the character speaks. The model
// asks in its own words: the tools hand it the next question from here. These are the floor
// under it, so that a turn of a claim never ends without a question. None names the
// character but by {name}. The Hindi lines use feminine first-person forms, as the
// character's gender in persona.json asks for.

// greetings open the call: one for each job, said without asking the model.
var greetings = map[job]map[string]string{
	atHome: {
		"en": "Hi, I'm {name} from Chhatri Insurance. I can get you a quote, check what your policies cover, or help you file a claim. What would you like to do?",
		"hi": "नमस्ते, मैं {name}, छतरी इंश्योरेंस से। मैं आपके लिए क्वोट बना सकती हूँ, पॉलिसी में क्या कवर है बता सकती हूँ, या क्लेम भरने में मदद कर सकती हूँ। बताइए, क्या करें?",
	},
	quoting: {
		"en": "Hi, I'm {name} from Chhatri. Tell me in a sentence or two what you'd like to insure, and I'll build your quote right here.",
		"hi": "नमस्ते, मैं {name}, छतरी से। एक-दो वाक्य में बताइए कि आप क्या इंश्योर करना चाहते हैं, मैं यहीं आपका क्वोट बना देती हूँ।",
	},
	explaining: {
		"en": "Hi {first}, I'm {name}. Ask me whether something is covered, and I'll show you the exact clause in your policy.",
		"hi": "नमस्ते {first}, मैं {name}। पूछिए कि कोई चीज़ कवर है या नहीं, मैं आपकी पॉलिसी में वही क्लॉज़ दिखा दूँगी।",
	},
	claiming: {
		"en": "Hi {first}, I'm {name}. I'm sorry you need to make a claim. Tell me what happened, in your own words, and I'll fill in the form as you talk.",
		"hi": "नमस्ते {first}, मैं {name}। क्लेम की ज़रूरत पड़ी, यह सुनकर दुख हुआ। अपने शब्दों में बताइए क्या हुआ, मैं साथ-साथ फ़ॉर्म भरती जाऊँगी।",
	},
}

// firstAsk is what the agent asks when go_to brought the customer to a job's page.
var firstAsk = map[job]map[string]string{
	atHome: {
		"en": "What would you like to do: a quote, a question about your cover, or a claim?",
		"hi": "बताइए, क्या करें: क्वोट, आपके कवर के बारे में सवाल, या क्लेम?",
	},
	quoting: {
		"en": "Tell me a little about what you'd like to insure, and I'll build the quote right here.",
		"hi": "थोड़ा बताइए कि क्या इंश्योर करना है, मैं यहीं क्वोट बना देती हूँ।",
	},
	explaining: {
		"en": "Here are your policies. What would you like to check?",
		"hi": "ये रहीं आपकी पॉलिसी। क्या देखना है?",
	},
	claiming: {
		"en": "Tell me what happened, and I'll fill in the form as you talk.",
		"hi": "बताइए क्या हुआ, मैं साथ-साथ फ़ॉर्म भरती जाऊँगी।",
	},
}

// fieldAsk is the question for each field of the claim form: one, short and spoken.
var fieldAsk = map[string]map[string]string{
	"policy_id": {
		"en": "Which policy is this claim on?",
		"hi": "यह क्लेम किस पॉलिसी पर है?",
	},
	"contact_phone": {
		"en": "Which mobile number should we reach you on?",
		"hi": "आपसे किस मोबाइल नंबर पर बात करें?",
	},
	"contact_email": {
		"en": "Which email should we write to?",
		"hi": "किस ईमेल पर लिखें?",
	},
	"incident_kind": {
		"en": "What happened: an accident, theft, fire, flood, vandalism or broken glass?",
		"hi": "क्या हुआ था: एक्सीडेंट, चोरी, आग, बाढ़, तोड़फोड़ या शीशा टूटा?",
	},
	"incident_date": {
		"en": "On what date did it happen?",
		"hi": "यह किस तारीख को हुआ?",
	},
	"incident_time": {
		"en": "At about what time?",
		"hi": "लगभग कितने बजे?",
	},
	"incident_city": {
		"en": "In which city did it happen?",
		"hi": "किस शहर में हुआ?",
	},
	"incident_location": {
		"en": "Where exactly, which road or landmark?",
		"hi": "ठीक कहाँ, कौन-सी सड़क या लैंडमार्क?",
	},
	"description": {
		"en": "Could you tell me briefly what happened?",
		"hi": "थोड़ा बताइए, हुआ क्या था?",
	},
	"vehicle_drivable": {
		"en": "Can the vehicle still be driven?",
		"hi": "क्या गाड़ी अभी चल सकती है?",
	},
	"driver_is_policyholder": {
		"en": "Were you driving at the time?",
		"hi": "क्या उस समय आप गाड़ी चला रहे थे?",
	},
	"driver_name": {
		"en": "Who was driving?",
		"hi": "गाड़ी कौन चला रहा था?",
	},
	"driver_licence": {
		"en": "What is the driving licence number?",
		"hi": "ड्राइविंग लाइसेंस का नंबर क्या है?",
	},
	"other_party_involved": {
		"en": "Was another vehicle or person involved?",
		"hi": "क्या कोई और गाड़ी या व्यक्ति शामिल था?",
	},
	"other_vehicle_number": {
		"en": "Do you have the other vehicle's number?",
		"hi": "क्या आपके पास दूसरी गाड़ी का नंबर है?",
	},
	"other_party_name": {
		"en": "Do you know the other person's name?",
		"hi": "क्या आपको दूसरे व्यक्ति का नाम पता है?",
	},
	"injuries": {
		"en": "Was anyone hurt?",
		"hi": "क्या किसी को चोट लगी?",
	},
	"police_reported": {
		"en": "Was it reported to the police?",
		"hi": "क्या पुलिस में रिपोर्ट हुई?",
	},
	"fir_number": {
		"en": "What is the FIR or complaint number?",
		"hi": "FIR या शिकायत का नंबर क्या है?",
	},
	"police_station": {
		"en": "At which police station?",
		"hi": "किस पुलिस स्टेशन में?",
	},
	"garage_id": {
		"en": "Which garage is the vehicle at, or going to?",
		"hi": "गाड़ी किस गैराज में है, या जाएगी?",
	},
	"garage_other_name": {
		"en": "What is the garage's name and address?",
		"hi": "गैराज का नाम और पता क्या है?",
	},
	"vehicle_location": {
		"en": "Where is the vehicle now: at a garage, at home, or on the roadside?",
		"hi": "गाड़ी अभी कहाँ है: गैराज में, घर पर, या सड़क पर?",
	},
	"estimate_amount": {
		"en": "Do you have the garage's repair estimate? How much is it?",
		"hi": "क्या गैराज ने रिपेयर का एस्टिमेट दिया है? कितना है?",
	},
	"patient_member": {
		"en": "Who is the patient?",
		"hi": "मरीज़ कौन है?",
	},
	"claim_mode": {
		"en": "Is this a cashless claim at a network hospital, or a reimbursement of bills you paid?",
		"hi": "यह नेटवर्क अस्पताल में कैशलेस क्लेम है, या आपने बिल भरा है और रीइंबर्समेंट चाहिए?",
	},
	"hospital_id": {
		"en": "Which hospital is it?",
		"hi": "कौन-सा अस्पताल है?",
	},
	"hospital_other_name": {
		"en": "What is the hospital's name and city?",
		"hi": "अस्पताल का नाम और शहर क्या है?",
	},
	"admission_date": {
		"en": "What was the date of admission, and of discharge if they're home?",
		"hi": "भर्ती किस तारीख को हुए, और डिस्चार्ज हो गए हों तो किस तारीख को?",
	},
	"discharge_date": {
		"en": "What was the date of discharge?",
		"hi": "डिस्चार्ज किस तारीख को हुआ?",
	},
	"ailment": {
		"en": "What was the illness or injury?",
		"hi": "बीमारी या चोट क्या थी?",
	},
	"treatment_kind": {
		"en": "Was it medical treatment, a surgery, a day-care procedure, or an accident?",
		"hi": "इलाज मेडिकल था, सर्जरी, डे-केयर, या एक्सीडेंट का?",
	},
	"treating_doctor": {
		"en": "What is the treating doctor's name?",
		"hi": "इलाज करने वाले डॉक्टर का नाम क्या है?",
	},
	"claim_amount": {
		"en": "About how much is the bill, or the hospital's estimate?",
		"hi": "बिल या अस्पताल का एस्टिमेट लगभग कितना है?",
	},
	"account_holder": {
		"en": "Shall I send the money to your {bank} account ending {last4}?",
		"hi": "क्या पैसे आपके {bank} खाते में भेज दूँ, जिसके आख़िरी अंक {last4} हैं?",
	},
	"bank_name": {
		"en": "Which bank should the money go to?",
		"hi": "पैसे किस बैंक में भेजें?",
	},
	"account_number": {
		"en": "What is the account number?",
		"hi": "खाता नंबर क्या है?",
	},
	"ifsc": {
		"en": "And the IFSC code?",
		"hi": "और IFSC कोड?",
	},
}

// lines are the ones a turn ends on when the model said nothing after its tool, and those
// that answer what the customer did on the page.
var lines = map[string]map[string]string{
	"ack": {
		"en": "Got it.",
		"hi": "ठीक है।",
	},
	"amount_ack": {
		"en": "Got it, {amount}.",
		"hi": "ठीक है, {amount}।",
	},
	"amount_check": {
		"en": "Just to check: is the amount {amount}?",
		"hi": "एक बार पक्का कर लूँ: रकम {amount} है?",
	},
	"amount_unclear": {
		"en": "Sorry, I didn't catch the amount. About how much is it, in rupees?",
		"hi": "माफ़ कीजिए, रकम ठीक से सुनाई नहीं दी। लगभग कितने रुपये हैं?",
	},
	"amount_small": {
		"en": "Just to check, I heard {amount}. Is that right, or did you mean lakh?",
		"hi": "एक बार पक्का कर लूँ, मैंने {amount} सुना। सही है, या आपका मतलब लाख से था?",
	},
	"not_taken": {
		"en": "Sorry, I couldn't fill that in. {ask}",
		"hi": "माफ़ कीजिए, यह भर नहीं पाई। {ask}",
	},
	"upload": {
		"en": "That's every detail. Now please upload {docs} with the buttons on screen, and I'll open the review.",
		"hi": "सारी जानकारी भर गई है। अब स्क्रीन पर बटन से {docs} अपलोड कर दीजिए, फिर मैं रिव्यू खोल दूँगी।",
	},
	"review": {
		"en": "That's everything. Here's the review: please tick the declaration and press Submit claim.",
		"hi": "सब भर गया है। यह रहा रिव्यू: डिक्लेरेशन पर टिक करके Submit claim दबा दीजिए।",
	},
	"uploaded_left": {
		"en": "Thanks, that's in. Still to upload: {docs}.",
		"hi": "धन्यवाद, यह आ गया। अभी अपलोड करना है: {docs}।",
	},
	"upload_only": {
		"en": "Please upload {docs} with the buttons on screen.",
		"hi": "स्क्रीन पर बटन से {docs} अपलोड कर दीजिए।",
	},
	"policy_open": {
		"en": "Here's your policy. What would you like to check in it?",
		"hi": "यह रही आपकी पॉलिसी। इसमें क्या देखना है?",
	},
	"start": {
		"en": "The {kind} claim form is open. {ask}",
		"hi": "{kind} क्लेम फ़ॉर्म खुल गया है। {ask}",
	},
	"which_policy": {
		"en": "The {kind} claim form is open. Which policy is it on?",
		"hi": "{kind} क्लेम फ़ॉर्म खुल गया है। यह किस पॉलिसी पर है?",
	},
	"quote": {
		"en": "Here's your quote.",
		"hi": "यह रहा आपका क्वोट।",
	},
	"quote_refused": {
		"en": "That combination doesn't work.",
		"hi": "यह कॉम्बिनेशन नहीं चलेगा।",
	},
	"clause": {
		"en": "Here's the clause.",
		"hi": "यह रहा वह क्लॉज़।",
	},
	"and": {
		"en": " and ",
		"hi": " और ",
	},
}

// kindName is the type of a claim as it is said.
var kindName = map[string]map[string]string{
	"motor": {
		"en": "motor",
		"hi": "मोटर",
	},
	"health": {
		"en": "health",
		"hi": "हेल्थ",
	},
}

// documentHindi is a document as it is said in Hindi. English has the form's own label.
var documentHindi = map[string]string{
	"driving_licence":   "ड्राइविंग लाइसेंस",
	"rc_copy":           "RC",
	"damage_photos":     "नुकसान की फ़ोटो",
	"fir_copy":          "FIR की कॉपी",
	"repair_estimate":   "गैराज का एस्टिमेट",
	"discharge_summary": "डिस्चार्ज समरी",
	"hospital_bills":    "अस्पताल का फ़ाइनल बिल और रसीदें",
	"reports":           "प्रिस्क्रिप्शन और जाँच की रिपोर्ट",
	"id_proof":          "मरीज़ का फ़ोटो ID",
	"cancelled_cheque":  "कैंसिल्ड चेक",
}

// switchedLine answers a press on the page's language toggle.
var switchedLine = map[string]string{
	"en": "Sure, let's continue in English.",
	"hi": "ज़रूर, अब हिंदी में बात करते हैं।",
}

// fill puts values in the {names} of a line: fill(line, "docs", "RC", "ask", "Which?").
func fill(line string, pairs ...string) string {
	for i := 0; i < len(pairs); i += 2 {
		pairs[i] = "{" + pairs[i] + "}"
	}
	return strings.NewReplacer(pairs...).Replace(line)
}

// line is one of lines in the call's language, with values for its {names}.
func (c *call) line(name string, pairs ...string) string {
	return fill(lines[name][c.lang], pairs...)
}

// documentsSaid names the documents in the middle of a sentence: "photos of the damage and
// copy of the FIR".
func documentsSaid(docs []document, lang string) string {
	names := make([]string, len(docs))
	for i, d := range docs {
		names[i] = strings.ToLower(d.Label[:1]) + d.Label[1:]
		if lang == "hi" {
			names[i] = documentHindi[d.ID]
		}
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + lines["and"][lang] + names[last]
}
