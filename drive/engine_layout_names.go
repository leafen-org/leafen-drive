package drive

// What a new presentation's layouts are called in the languages Leafen is read
// in (engine_template_prompts.go puts them in the file). English is the blank
// file's own.

import "golang.org/x/text/language"

// blankLayouts are the blank presentation's layouts, by the names it has for them.
var blankLayouts = [...]string{
	"Title Slide", "Title and Content", "Section Header", "Two Content", "Comparison", "Title Only", "Blank", "Content with Caption",
	"Picture with Caption", "Title and Vertical Text", "Vertical Title and Text",
}

// layoutNames are those layouts' names, in the same order, by Leafen's language codes.
var layoutNames = map[string][len(blankLayouts)]string{
	"af": {
		"Titelskyfie", "Titel en inhoud", "Afdelingsopskrif", "Twee inhoud", "Vergelyking", "Slegs titel", "Leeg", "Inhoud met byskrif",
		"Prent met byskrif", "Titel en vertikale teks", "Vertikale titel en teks",
	},
	"am": {
		"የርዕስ ስላይድ", "ርዕስ እና ይዘት", "የክፍል አርዕስት", "ሁለት ይዘቶች", "ንጽጽር", "ርዕስ ብቻ", "ባዶ", "ይዘት ከመግለጫ ጋር", "ምስል ከመግለጫ ጋር", "ርዕስ እና አቀባዊ ጽሑፍ", "አቀባዊ ርዕስ እና ጽሑፍ",
	},
	"ar": {
		"شريحة العنوان", "العنوان والمحتوى", "عنوان القسم", "محتويان", "مقارنة", "العنوان فقط", "فارغ", "محتوى مع تسمية توضيحية", "صورة مع تسمية توضيحية",
		"عنوان ونص عمودي", "عنوان عمودي ونص",
	},
	"az": {
		"Başlıq slaydı", "Başlıq və məzmun", "Bölmə başlığı", "İki məzmun", "Müqayisə", "Yalnız başlıq", "Boş", "Alt yazılı məzmun", "Alt yazılı şəkil",
		"Başlıq və şaquli mətn", "Şaquli başlıq və mətn",
	},
	"bg": {
		"Заглавен слайд", "Заглавие и съдържание", "Заглавие на секция", "Две колони", "Сравнение", "Само заглавие", "Празно", "Съдържание с надпис",
		"Изображение с надпис", "Заглавие и вертикален текст", "Вертикално заглавие и текст",
	},
	"bn": {
		"শিরোনাম স্লাইড", "শিরোনাম ও কনটেন্ট", "সেকশনের শিরোনাম", "দুটি কনটেন্ট", "তুলনা", "শুধু শিরোনাম", "ফাঁকা", "ক্যাপশনসহ কনটেন্ট", "ক্যাপশনসহ ছবি",
		"শিরোনাম ও উল্লম্ব টেক্সট", "উল্লম্ব শিরোনাম ও টেক্সট",
	},
	"cs": {
		"Úvodní snímek", "Nadpis a obsah", "Záhlaví oddílu", "Dva obsahy", "Srovnání", "Jen nadpis", "Prázdný", "Obsah s popiskem", "Obrázek s popiskem",
		"Nadpis a svislý text", "Svislý nadpis a text",
	},
	"da": {
		"Titelslide", "Titel og indhold", "Sektionsoverskrift", "To indhold", "Sammenligning", "Kun titel", "Tom", "Indhold med billedtekst",
		"Billede med billedtekst", "Titel og lodret tekst", "Lodret titel og tekst",
	},
	"de": {
		"Titelfolie", "Titel und Inhalt", "Abschnittsüberschrift", "Zwei Inhalte", "Vergleich", "Nur Titel", "Leer", "Inhalt mit Beschriftung",
		"Bild mit Beschriftung", "Titel und vertikaler Text", "Vertikaler Titel und Text",
	},
	"el": {
		"Διαφάνεια τίτλου", "Τίτλος και περιεχόμενο", "Κεφαλίδα ενότητας", "Δύο περιεχόμενα", "Σύγκριση", "Μόνο τίτλος", "Κενή", "Περιεχόμενο με λεζάντα",
		"Εικόνα με λεζάντα", "Τίτλος και κατακόρυφο κείμενο", "Κατακόρυφος τίτλος και κείμενο",
	},
	"es": {
		"Diapositiva de título", "Título y contenido", "Encabezado de sección", "Dos contenidos", "Comparación", "Solo el título", "En blanco",
		"Contenido con título", "Imagen con título", "Título y texto vertical", "Título vertical y texto",
	},
	"fa": {
		"اسلاید عنوان", "عنوان و محتوا", "عنوان بخش", "دو محتوا", "مقایسه", "فقط عنوان", "خالی", "محتوا با شرح", "تصویر با شرح", "عنوان و متن عمودی",
		"عنوان عمودی و متن",
	},
	"fi": {
		"Otsikkodia", "Otsikko ja sisältö", "Osion otsikko", "Kaksi sisältöä", "Vertailu", "Vain otsikko", "Tyhjä", "Sisältö ja kuvateksti",
		"Kuva ja kuvateksti", "Otsikko ja pystysuora teksti", "Pystysuora otsikko ja teksti",
	},
	"fil": {
		"Slide ng pamagat", "Pamagat at nilalaman", "Header ng seksyon", "Dalawang nilalaman", "Paghahambing", "Pamagat lang", "Blangko",
		"Nilalamang may caption", "Larawang may caption", "Pamagat at patayong teksto", "Patayong pamagat at teksto",
	},
	"fr": {
		"Diapositive de titre", "Titre et contenu", "Titre de section", "Deux contenus", "Comparaison", "Titre seul", "Vide", "Contenu avec légende",
		"Image avec légende", "Titre et texte vertical", "Titre vertical et texte",
	},
	"gu": {
		"શીર્ષકની સ્લાઇડ", "શીર્ષક અને સામગ્રી", "વિભાગનું મથાળું", "બે સામગ્રી", "સરખામણી", "ફક્ત શીર્ષક", "ખાલી", "કૅપ્શન સાથેની સામગ્રી",
		"કૅપ્શન સાથેની છબી", "શીર્ષક અને ઊભું ટેક્સ્ટ", "ઊભું શીર્ષક અને ટેક્સ્ટ",
	},
	"ha": {
		"Faifan take", "Take da abun ciki", "Kan sashe", "Abun ciki biyu", "Kwatantawa", "Take kawai", "Fanko", "Abun ciki da bayani", "Hoto da bayani",
		"Take da rubutun tsaye", "Take na tsaye da rubutu",
	},
	"he": {
		"שקופית כותרת", "כותרת ותוכן", "כותרת קטע", "שני תכנים", "השוואה", "כותרת בלבד", "ריקה", "תוכן עם כיתוב", "תמונה עם כיתוב", "כותרת וטקסט אנכי",
		"כותרת וטקסט אנכיים",
	},
	"hi": {
		"शीर्षक स्लाइड", "शीर्षक और सामग्री", "सेक्शन शीर्षक", "दो सामग्रियाँ", "तुलना", "केवल शीर्षक", "खाली", "कैप्शन सहित सामग्री", "कैप्शन सहित इमेज",
		"शीर्षक और लंबवत टेक्स्ट", "लंबवत शीर्षक और टेक्स्ट",
	},
	"hr": {
		"Naslovni slajd", "Naslov i sadržaj", "Zaglavlje odjeljka", "Dva sadržaja", "Usporedba", "Samo naslov", "Prazno", "Sadržaj s natpisom",
		"Slika s natpisom", "Naslov i okomiti tekst", "Okomiti naslov i tekst",
	},
	"hu": {
		"Címdia", "Cím és tartalom", "Szakaszfejléc", "Két tartalom", "Összehasonlítás", "Csak cím", "Üres", "Tartalom felirattal", "Kép felirattal",
		"Cím és függőleges szöveg", "Függőleges cím és szöveg",
	},
	"id": {
		"Slide judul", "Judul dan konten", "Header bagian", "Dua konten", "Perbandingan", "Hanya judul", "Kosong", "Konten dengan keterangan",
		"Gambar dengan keterangan", "Judul dan teks vertikal", "Judul vertikal dan teks",
	},
	"it": {
		"Diapositiva titolo", "Titolo e contenuto", "Intestazione sezione", "Due contenuti", "Confronto", "Solo titolo", "Vuoto",
		"Contenuto con didascalia", "Immagine con didascalia", "Titolo e testo verticale", "Titolo e testo verticali",
	},
	"ja": {
		"タイトルスライド", "タイトルとコンテンツ", "セクションヘッダー", "2つのコンテンツ", "比較", "タイトルのみ", "空白", "キャプション付きのコンテンツ", "キャプション付きの画像", "タイトルと縦書きテキスト", "縦書きのタイトルとテキスト",
	},
	"kk": {
		"Титулдық слайд", "Тақырып және мазмұн", "Бөлім тақырыбы", "Екі бөлікті мазмұн", "Салыстыру", "Тек тақырып", "Бос", "Тақырыпшасы бар мазмұн",
		"Тақырыпшасы бар сурет", "Тақырып және тік мәтін", "Тік тақырып және мәтін",
	},
	"km": {
		"ស្លាយចំណងជើង", "ចំណងជើង និងខ្លឹមសារ", "ចំណងជើងផ្នែក", "ខ្លឹមសារពីរ", "ការប្រៀបធៀប", "ចំណងជើងតែប៉ុណ្ណោះ", "ទទេ", "ខ្លឹមសារជាមួយពាក្យពណ៌នា",
		"រូបភាពជាមួយពាក្យពណ៌នា", "ចំណងជើង និងអត្ថបទបញ្ឈរ", "ចំណងជើងបញ្ឈរ និងអត្ថបទ",
	},
	"kn": {
		"ಶೀರ್ಷಿಕೆ ಸ್ಲೈಡ್", "ಶೀರ್ಷಿಕೆ ಮತ್ತು ವಿಷಯ", "ವಿಭಾಗ ಶೀರ್ಷಿಕೆ", "ಎರಡು ವಿಷಯಗಳು", "ಹೋಲಿಕೆ", "ಶೀರ್ಷಿಕೆ ಮಾತ್ರ", "ಖಾಲಿ", "ಕ್ಯಾಪ್ಶನ್‌ನೊಂದಿಗೆ ವಿಷಯ",
		"ಕ್ಯಾಪ್ಶನ್‌ನೊಂದಿಗೆ ಚಿತ್ರ", "ಶೀರ್ಷಿಕೆ ಮತ್ತು ಲಂಬ ಪಠ್ಯ", "ಲಂಬ ಶೀರ್ಷಿಕೆ ಮತ್ತು ಪಠ್ಯ",
	},
	"ko": {
		"제목 슬라이드", "제목과 내용", "구역 제목", "내용 두 칸", "비교", "제목만", "빈 슬라이드", "내용과 설명", "그림과 설명", "제목과 세로쓰기", "세로쓰기 제목과 내용",
	},
	"ml": {
		"ശീർഷക സ്ലൈഡ്", "ശീർഷകവും ഉള്ളടക്കവും", "വിഭാഗ ശീർഷകം", "രണ്ട് ഉള്ളടക്കങ്ങൾ", "താരതമ്യം", "ശീർഷകം മാത്രം", "ശൂന്യം", "അടിക്കുറിപ്പുള്ള ഉള്ളടക്കം",
		"അടിക്കുറിപ്പുള്ള ചിത്രം", "ശീർഷകവും ലംബ ടെക്സ്റ്റും", "ലംബ ശീർഷകവും ടെക്സ്റ്റും",
	},
	"mr": {
		"शीर्षक स्लाइड", "शीर्षक आणि सामग्री", "विभागाचे शीर्षक", "दोन सामग्री भाग", "तुलना", "फक्त शीर्षक", "कोरी", "कॅप्शनसह सामग्री", "कॅप्शनसह चित्र",
		"शीर्षक आणि उभा मजकूर", "उभे शीर्षक आणि मजकूर",
	},
	"ms": {
		"Slaid tajuk", "Tajuk dan kandungan", "Tajuk bahagian", "Dua kandungan", "Perbandingan", "Tajuk sahaja", "Kosong", "Kandungan dengan kapsyen",
		"Gambar dengan kapsyen", "Tajuk dan teks menegak", "Tajuk menegak dan teks",
	},
	"my": {
		"ခေါင်းစဉ် ဆလိုက်", "ခေါင်းစဉ်နှင့် အကြောင်းအရာ", "အပိုင်းခေါင်းစီး", "အကြောင်းအရာ နှစ်ခု", "နှိုင်းယှဉ်မှု", "ခေါင်းစဉ်သာ", "အလွတ်",
		"စာတန်းပါ အကြောင်းအရာ", "စာတန်းပါ ပုံ", "ခေါင်းစဉ်နှင့် ဒေါင်လိုက်စာသား", "ဒေါင်လိုက် ခေါင်းစဉ်နှင့် စာသား",
	},
	"nb": {
		"Tittellysbilde", "Tittel og innhold", "Seksjonsoverskrift", "To innhold", "Sammenligning", "Bare tittel", "Tomt", "Innhold med bildetekst",
		"Bilde med bildetekst", "Tittel og loddrett tekst", "Loddrett tittel og tekst",
	},
	"ne": {
		"शीर्षक स्लाइड", "शीर्षक र सामग्री", "खण्ड हेडर", "दुई सामग्री", "तुलना", "शीर्षक मात्र", "खाली", "क्याप्सनसहित सामग्री", "क्याप्सनसहित तस्बिर",
		"शीर्षक र ठाडो पाठ", "ठाडो शीर्षक र पाठ",
	},
	"nl": {
		"Titeldia", "Titel en inhoud", "Sectiekop", "Twee inhoudsplaatsen", "Vergelijking", "Alleen titel", "Leeg", "Inhoud met bijschrift",
		"Afbeelding met bijschrift", "Titel en verticale tekst", "Verticale titel en tekst",
	},
	"pa": {
		"ਸਿਰਲੇਖ ਸਲਾਈਡ", "ਸਿਰਲੇਖ ਅਤੇ ਸਮੱਗਰੀ", "ਸੈਕਸ਼ਨ ਸਿਰਲੇਖ", "ਦੋ ਸਮੱਗਰੀ", "ਤੁਲਨਾ", "ਸਿਰਫ਼ ਸਿਰਲੇਖ", "ਖਾਲੀ", "ਕੈਪਸ਼ਨ ਵਾਲੀ ਸਮੱਗਰੀ", "ਕੈਪਸ਼ਨ ਵਾਲੀ ਤਸਵੀਰ",
		"ਸਿਰਲੇਖ ਅਤੇ ਲੰਬਕਾਰੀ ਟੈਕਸਟ", "ਲੰਬਕਾਰੀ ਸਿਰਲੇਖ ਅਤੇ ਟੈਕਸਟ",
	},
	"pl": {
		"Slajd tytułowy", "Tytuł i treść", "Nagłówek sekcji", "Dwa bloki treści", "Porównanie", "Tylko tytuł", "Pusty", "Treść z podpisem",
		"Obraz z podpisem", "Tytuł i tekst pionowy", "Pionowy tytuł i tekst",
	},
	"pt-BR": {
		"Slide de título", "Título e conteúdo", "Cabeçalho da seção", "Dois conteúdos", "Comparação", "Somente título", "Em branco",
		"Conteúdo com legenda", "Imagem com legenda", "Título e texto vertical", "Título vertical e texto",
	},
	"pt-PT": {
		"Diapositivo de título", "Título e conteúdo", "Cabeçalho da secção", "Dois conteúdos", "Comparação", "Apenas título", "Em branco",
		"Conteúdo com legenda", "Imagem com legenda", "Título e texto vertical", "Título e texto verticais",
	},
	"ro": {
		"Diapozitiv cu titlu", "Titlu și conținut", "Antet de secțiune", "Două conținuturi", "Comparație", "Doar titlu", "Gol", "Conținut cu legendă",
		"Imagine cu legendă", "Titlu și text vertical", "Titlu vertical și text",
	},
	"ru": {
		"Титульный слайд", "Заголовок и текст", "Заголовок раздела", "Два объекта", "Сравнение", "Только заголовок", "Пустой слайд",
		"Содержимое с подписью", "Рисунок с подписью", "Заголовок и вертикальный текст", "Вертикальный заголовок и текст",
	},
	"si": {
		"මාතෘකා ස්ලයිඩය", "මාතෘකාව සහ අන්තර්ගතය", "කොටස් ශීර්ෂකය", "අන්තර්ගත දෙකක්", "සංසන්දනය", "මාතෘකාව පමණි", "හිස්", "විස්තර පාඨය සහිත අන්තර්ගතය",
		"විස්තර පාඨය සහිත රූපය", "මාතෘකාව සහ සිරස් පෙළ", "සිරස් මාතෘකාව සහ පෙළ",
	},
	"sk": {
		"Titulná snímka", "Názov a obsah", "Záhlavie sekcie", "Dva obsahy", "Porovnanie", "Len názov", "Prázdna", "Obsah s popisom", "Obrázok s popisom",
		"Názov a zvislý text", "Zvislý názov a text",
	},
	"sl": {
		"Diapozitiv z naslovom", "Naslov in vsebina", "Glava razdelka", "Dve vsebini", "Primerjava", "Samo naslov", "Prazno", "Vsebina z napisom",
		"Slika z napisom", "Naslov in navpično besedilo", "Navpični naslov in besedilo",
	},
	"sr": {
		"Слајд са насловом", "Наслов и садржај", "Заглавље одељка", "Два садржаја", "Поређење", "Само наслов", "Празно", "Садржај са натписом",
		"Слика са натписом", "Наслов и вертикални текст", "Вертикални наслов и текст",
	},
	"sv": {
		"Titelbild", "Titel och innehåll", "Avsnittsrubrik", "Två innehållsdelar", "Jämförelse", "Endast titel", "Tom", "Innehåll med bildtext",
		"Bild med bildtext", "Titel och vertikal text", "Vertikal titel och text",
	},
	"sw": {
		"Slaidi ya kichwa", "Kichwa na maudhui", "Kichwa cha sehemu", "Maudhui mawili", "Ulinganisho", "Kichwa pekee", "Tupu", "Maudhui yenye maelezo",
		"Picha yenye maelezo", "Kichwa na maandishi ya wima", "Kichwa cha wima na maandishi",
	},
	"ta": {
		"தலைப்பு ஸ்லைடு", "தலைப்பும் உள்ளடக்கமும்", "பிரிவுத் தலைப்பு", "இரண்டு உள்ளடக்கங்கள்", "ஒப்பீடு", "தலைப்பு மட்டும்", "வெற்று",
		"விளக்கக்குறிப்புடன் உள்ளடக்கம்", "விளக்கக்குறிப்புடன் படம்", "தலைப்பும் செங்குத்து உரையும்", "செங்குத்துத் தலைப்பும் உரையும்",
	},
	"te": {
		"శీర్షిక స్లైడ్", "శీర్షిక మరియు కంటెంట్", "విభాగ శీర్షిక", "రెండు కంటెంట్‌లు", "పోలిక", "శీర్షిక మాత్రమే", "ఖాళీ", "క్యాప్షన్‌తో కంటెంట్",
		"క్యాప్షన్‌తో చిత్రం", "శీర్షిక మరియు నిలువు టెక్స్ట్", "నిలువు శీర్షిక మరియు టెక్స్ట్",
	},
	"th": {
		"สไลด์ชื่อเรื่อง", "ชื่อเรื่องและเนื้อหา", "ส่วนหัวของส่วน", "เนื้อหาสองส่วน", "การเปรียบเทียบ", "ชื่อเรื่องเท่านั้น", "ว่างเปล่า",
		"เนื้อหาที่มีคำบรรยายภาพ", "รูปภาพที่มีคำบรรยายภาพ", "ชื่อเรื่องและข้อความแนวตั้ง", "ชื่อเรื่องแนวตั้งและข้อความ",
	},
	"tr": {
		"Başlık slaytı", "Başlık ve içerik", "Bölüm başlığı", "İki içerik", "Karşılaştırma", "Yalnızca başlık", "Boş", "Açıklamalı içerik",
		"Açıklamalı görsel", "Başlık ve dikey metin", "Dikey başlık ve metin",
	},
	"uk": {
		"Титульний слайд", "Заголовок і вміст", "Заголовок розділу", "Два блоки вмісту", "Порівняння", "Лише заголовок", "Порожній", "Вміст із підписом",
		"Зображення з підписом", "Заголовок і вертикальний текст", "Вертикальний заголовок і текст",
	},
	"ur": {
		"عنوان والی سلائیڈ", "عنوان اور مواد", "سیکشن کا عنوان", "مواد کے دو حصے", "موازنہ", "صرف عنوان", "خالی", "کیپشن کے ساتھ مواد",
		"کیپشن کے ساتھ تصویر", "عنوان اور عمودی متن", "عمودی عنوان اور متن",
	},
	"uz": {
		"Sarlavha slaydi", "Sarlavha va mazmun", "Bo‘lim sarlavhasi", "Ikkita mazmun", "Taqqoslash", "Faqat sarlavha", "Bo‘sh", "Ostki yozuvli mazmun",
		"Ostki yozuvli rasm", "Sarlavha va vertikal matn", "Vertikal sarlavha va matn",
	},
	"vi": {
		"Trang tiêu đề", "Tiêu đề và nội dung", "Tiêu đề phần", "Hai nội dung", "So sánh", "Chỉ có tiêu đề", "Trống", "Nội dung có chú thích",
		"Hình ảnh có chú thích", "Tiêu đề và văn bản dọc", "Tiêu đề dọc và văn bản",
	},
	"zh-Hans": {
		"标题幻灯片", "标题和内容", "节标题", "两栏内容", "比较", "仅标题", "空白", "内容和题注", "图片和题注", "标题和竖排文字", "竖排标题和文字",
	},
	"zh-Hant": {
		"標題投影片", "標題與內容", "章節標題", "兩項內容", "比較", "僅標題", "空白", "內容與圖說", "圖片與圖說", "標題與直排文字", "直排標題與文字",
	},
}

// layoutNamesIn is what each of the blank presentation's layouts is called in a
// language, by the name it has there; nil in English and in a language Leafen
// isn't read in. A code with more than Leafen's has (ko-KR) is its language's.
func layoutNamesIn(code string) map[string]string {
	names, known := layoutNames[code]
	if !known {
		tag, err := language.Parse(code)
		if err != nil {
			return nil
		}
		base, _ := tag.Base()
		if names, known = layoutNames[base.String()]; !known {
			return nil
		}
	}
	called := make(map[string]string, len(names))
	for at, name := range names {
		called[blankLayouts[at]] = name
	}
	return called
}
