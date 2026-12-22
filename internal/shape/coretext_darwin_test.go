//lint:file-ignore ST1018 the joiners are part of the samples

package shape

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/0xdsqr/gesso/internal/opentype"
	"github.com/0xdsqr/gesso/objc"
)

// samples are texts in the scripts of fonts that come with macOS. Only fonts
// with OpenType tables are here: CoreText prefers Apple's own where a font
// has both.
var samples = []struct {
	fonts string
	text  string
}{
	{"Arial.ttf Times*New*Roman.ttf SFArabic.ttf NotoNastaliq.ttc", `يولد جميع الناس أحرارًا متساوين في الكرامة والحقوق وقد وهبوا عقلاً وضميرًا وعليهم أن يعامل بعضهم بعضًا بروح الإخاء
		لا إله إلا الله محمد رسول الله السَّلَامُ عَلَيْكُمْ وَرَحْمَةُ ٱللّٰهِ بِسْمِ مُحَمَّدٌ شَدَّة لأ لإ لآ ببلا للا
		تمام انسان آزاد اور حقوق و عزت کے اعتبار سے برابر پیدا ہوئے ہیں انہیں ضمیر اور عقل ودیعت ہوئی ہے گچپژ کیا ہے
		تمام افراد بشر آزاد به دنیا می‌آیند و از لحاظ حیثیت و حقوق با هم برابرند ـــ بـ ـبـ ب‍`},
	{"SFHebrew.ttf Arial.ttf Times*New*Roman.ttf", `כל בני אדם נולדו בני חורין ושווים בערכם ובזכויותיהם כולם חוננו בתבונה ובמצפון
		בְּרֵאשִׁית בָּרָא אֱלֹהִים אֵת הַשָּׁמַיִם וְאֵת הָאָרֶץ שׁוֹב לוֹ כּוּ`},
	{"ThonburiUI.ttc", `มนุษย์ทั้งหลายเกิดมามีอิสระและเสมอภาคกันในเกียรติศักดิ์และสิทธิ ต่างมีเหตุผลและมโนธรรม น้ำ ที่ ปี่ ฟ้า ญู ฐู ป่า ฝั้น กำ ปั๊ม ซึ้ง ก็ เป็น ผู้ใหญ่`},
	{"Kohinoor.ttc", `सभी मनुष्यों को गौरव और अधिकारों के मामले में जन्मजात स्वतन्त्रता और समानता प्राप्त है उन्हें बुद्धि और अन्तरात्मा की देन प्राप्त है और परस्पर उन्हें भाईचारे के भाव से बर्ताव करना चाहिए
		क्षत्रिय ज्ञान श्री कर्म धर्म र्कि र्कीं क्र ट्र द्ध द्व्य ह्म स्त्री ड्रम ऱ्या फ़िल्म ज़रूर हिन्दी किंतु विद्यार्थी शक्ति क्‍ष क्‌ष र्‍य निर्माण र्त्स्न्य कृष्ण हृदय रु रू ऑफ़िस पूर्ण द्वितीय अर्द्ध`},
	{"KohinoorBangla.ttc", `সমস্ত মানুষ স্বাধীনভাবে সমান মর্যাদা এবং অধিকার নিয়ে জন্মগ্রহণ করে তাঁদের বিবেক এবং বুদ্ধি আছে সুতরাং সকলেরই একে অপরের প্রতি ভ্রাতৃত্বসুলভ মনোভাব নিয়ে আচরণ করা উচিত
		ক্ষ জ্ঞ র্ক র্কি কো কৌ কে কৈ স্ত্রী ব্যক্তি র‍্যাব কর্ম শ্রী কৃষ্ণ হৃদয় চন্দ্র উৎসব ত্ত্ব ন্ত্র্য`},
	{"KohinoorGujarati.ttc", `પ્રતિષ્ઠા અને અધિકારોની દૃષ્ટિએ સર્વ માનવો જન્મથી સ્વતંત્ર અને સમાન હોય છે તેમનામાં વિચારશક્તિ અને અંતઃકરણ હોય છે ક્ષ જ્ઞ શ્રી ર્કિ કર્મ ટ્ર સ્ત્રી દ્ધ વિદ્યાર્થી`},
	{"KohinoorTelugu.ttc", `ప్రతిపత్తిస్వత్వముల విషయమున మానవులెల్లరును జన్మతః స్వతంత్రులును సమానులును నగుదురు వారు వివేచన అంతఃకరణ సంపన్నులగుటచే పరస్పరము భ్రాతృభావముతో వర్తింపవలయును క్ష జ్ఞ స్త్రీ కై కొ కో కౌ క్ర ర్క కర్మ`},
	{"MuktaMahee.ttc", `ਸਾਰਾ ਮਨੁੱਖੀ ਪਰਿਵਾਰ ਆਪਣੀ ਮਹਿਮਾ ਸ਼ਾਨ ਅਤੇ ਹੱਕਾਂ ਦੇ ਪੱਖੋਂ ਜਨਮ ਤੋਂ ਹੀ ਆਜ਼ਾਦ ਹੈ ਅਤੇ ਸੁਤੇ ਸਿੱਧ ਸਾਰੇ ਲੋਕ ਬਰਾਬਰ ਹਨ ਪ੍ਰ ਸ੍ਵ ਪੜ੍ਹ ਕਿ ਸ੍ਰੀ`},
	{"NotoSansKannada.ttc", `ಎಲ್ಲಾ ಮಾನವರೂ ಸ್ವತಂತ್ರರಾಗಿಯೇ ಜನಿಸಿದ್ದಾರೆ ಹಾಗೂ ಘನತೆ ಮತ್ತು ಹಕ್ಕುಗಳಲ್ಲಿ ಸಮಾನರಾಗಿದ್ದಾರೆ ವಿವೇಕ ಮತ್ತು ಅಂತಃಕರಣ ಕ್ಷ ಜ್ಞ ಸ್ತ್ರೀ ಕೈ ಕೊ ಕೋ ಕೌ ಕರ್ಮ ರ್ಕಿ ಕೃಷ್ಣ ಕೀ`},
	{"NotoSansOriya.ttc", `ସମସ୍ତ ମନୁଷ୍ୟ ଜନ୍ମକାଳରୁ ସ୍ୱାଧୀନ ସେମାନଙ୍କର ମର୍ଯ୍ୟାଦା ଓ ଅଧିକାର ସମାନ ସେମାନଙ୍କଠାରେ ପ୍ରଜ୍ଞା ଓ ବିବେକ ନିହିତ ଅଛି କ୍ଷ ଜ୍ଞ କର୍ମ କୋ କୌ କୈ ସ୍ତ୍ରୀ`},
	{"Tamil*Sangam*MN.ttc", `மனிதப் பிறிவியினர் சகலரும் சுதந்திரமாகவே பிறக்கின்றனர் அவர்கள் மதிப்பிலும் உரிமைகளிலும் சமமானவர்கள் நியாயத்தையும் மனச்சாட்சியையும் இயற்பண்பாகப் பெற்றவர்கள் க்ஷ ஸ்ரீ கெ கே கை கொ கோ கௌ கு கூ து டி டீ`},
	{"Arial.ttf Times*New*Roman.ttf", "AVATAR To Wa office fi fl ffi cafe\u0301 e\u0302\u0301 o\u0308 Å A\u030A x\u0301 \u0418\u0306 Việt Nam điều kiện ệ"},
	{"ヒラ*W3.ttc", "すべての人間は、生まれながらにして自由であり、 か\u3099 ハ\u309A office"},
	{"AppleSDGothicNeo.ttc", "모든 인간은 태어날 때부터 자유로우며 \u1112\u1161\u11AB\u1100\u1173\u11AF"},
}

// TestShapeLikeCoreText compares the glyphs of each word, and where they go,
// with the system's. It depends on the machine, so it only runs with
// GESSO_LIVE=1.
func TestShapeLikeCoreText(t *testing.T) {
	if os.Getenv("GESSO_LIVE") != "1" {
		t.Skip("set GESSO_LIVE=1 to compare with CoreText")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ct := newCoreText(t)
	for _, sample := range samples {
		for _, name := range strings.Fields(sample.fonts) {
			found, _ := filepath.Glob("/System/Library/Fonts/" + name)
			more, _ := filepath.Glob("/System/Library/Fonts/Supplemental/" + name)
			if found = append(found, more...); len(found) == 0 {
				t.Logf("no font %s", name)
				continue
			}
			data, err := os.ReadFile(found[0])
			if err != nil {
				t.Fatal(err)
			}
			f, err := opentype.Parse(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			pool := objc.Class("NSAutoreleasePool").Send(objc.Sel("new"))
			font := ct.font(found[0], f.UnitsPerEm)
			s := NewShaper(f)
			words, wrong := 0, 0
			for _, w := range strings.Fields(sample.text) {
				words++
				got, want := line(f, s, w), ct.layout(font, w, f.Glyph(' '))
				// What a variable font looks like by default is not what
				// CoreText picks, so only the glyphs can be compared.
				if len(f.Table("fvar")) > 0 {
					got, want = onlyGlyphs(got), onlyGlyphs(want)
				}
				// The system puts marks on the last letter of a ligature and
				// not on their own.
				if ligatureMarks := name != "SFArabic.ttf" && (w == "السَّلَامُ" || w == "ٱللّٰهِ"); !close(got, want) && !ligatureMarks {
					if wrong++; wrong <= 6 {
						t.Errorf("%s: %s %U\n got %v\nwant %v", filepath.Base(found[0]), w, []rune(w), got, want)
					}
				}
			}
			t.Logf("%s: %d of %d words differ", filepath.Base(found[0]), wrong, words)
			font.Send(objc.Sel("release"))
			pool.Send(objc.Sel("drain"))
		}
	}
}

type placed struct {
	g    opentype.GlyphID
	x, y int
}

func (p placed) String() string { return fmt.Sprintf("%d@%d,%d", p.g, p.x, p.y) }

func onlyGlyphs(ps []placed) []placed {
	for i := range ps {
		ps[i].x, ps[i].y = 0, 0
	}
	return ps
}

func close(a, b []placed) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].g != b[i].g || max(a[i].x-b[i].x, b[i].x-a[i].x) > 2 || max(a[i].y-b[i].y, b[i].y-a[i].y) > 2 {
			return false
		}
	}
	return true
}

// line lays a word out as the system does, from left to right.
func line(f *opentype.Font, s *Shaper, w string) (out []placed) {
	rs := []rune(w)
	var b Bidi
	b.Resolve(rs, -1)
	scripts := Scripts(rs, nil)
	x := 0
	for _, r := range Order(b.Levels) {
		right := b.Levels[r[0]]&1 != 0
		var glyphs []opentype.ShapedGlyph
		for lo := r[0]; lo < r[1]; {
			hi := lo
			for hi < r[1] && scripts[hi] == scripts[lo] {
				hi++
			}
			glyphs = append(glyphs, s.Shape(rs, lo, hi, scripts[lo], right)...)
			lo = hi
		}
		for i := range glyphs {
			g := glyphs[i]
			if right {
				g = glyphs[len(glyphs)-1-i]
			}
			if g.Joiner == opentype.Visible || g.Changed {
				out = append(out, placed{g.ID, x + int(g.X), int(g.Y)})
			}
			x += int(g.Advance)
		}
	}
	return out
}

type coreText struct {
	descriptors, create, line, runs, count, glyphs, positions objc.Func
	fontKey                                                   objc.ID
	ids                                                       [256]uint16
	points                                                    [256]objc.Point
}

func newCoreText(t *testing.T) *coreText {
	lib, err := objc.Load("/System/Library/Frameworks/CoreText.framework/CoreText")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := objc.Load("/System/Library/Frameworks/Foundation.framework/Foundation"); err != nil {
		t.Fatal(err)
	}
	ct := new(coreText)
	for name, fn := range map[string]*objc.Func{
		"CTFontManagerCreateFontDescriptorsFromURL": &ct.descriptors,
		"CTFontCreateWithFontDescriptor":            &ct.create,
		"CTLineCreateWithAttributedString":          &ct.line,
		"CTLineGetGlyphRuns":                        &ct.runs,
		"CTRunGetGlyphCount":                        &ct.count,
		"CTRunGetGlyphs":                            &ct.glyphs,
		"CTRunGetPositions":                         &ct.positions,
	} {
		if *fn, err = lib.Symbol(name); err != nil {
			t.Fatal(err)
		}
	}
	if ct.fontKey, err = lib.Constant("kCTFontAttributeName"); err != nil {
		t.Fatal(err)
	}
	return ct
}

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	id := objc.Class("NSString").Send(objc.Sel("stringWithUTF8String:"), objc.ToC(unsafe.Pointer(&b[0])))
	runtime.KeepAlive(b)
	return id
}

func (ct *coreText) font(path string, size int) objc.ID {
	url := objc.Class("NSURL").Send(objc.Sel("fileURLWithPath:"), nsString(path))
	ds := objc.ID(ct.descriptors.Call(url))
	defer ds.Send(objc.Sel("release"))
	return objc.ID(ct.create.Call(ds.Send(objc.Sel("objectAtIndex:"), 0), float64(size), uintptr(0)))
}

// layout leaves out the glyph for spaces, which the system shows for
// characters that show nothing.
func (ct *coreText) layout(font objc.ID, s string, space opentype.GlyphID) (out []placed) {
	attrs := objc.Class("NSDictionary").Send(objc.Sel("dictionaryWithObject:forKey:"), font, ct.fontKey)
	text := objc.Class("NSAttributedString").Send(objc.Sel("alloc")).
		Send(objc.Sel("initWithString:attributes:"), nsString(s), attrs)
	defer text.Send(objc.Sel("release"))
	line := objc.ID(ct.line.Call(text))
	defer line.Send(objc.Sel("release"))
	runs := objc.ID(ct.runs.Call(line))
	for i := range runs.Int(objc.Sel("count")) {
		run := runs.Send(objc.Sel("objectAtIndex:"), i)
		n := min(int(ct.count.Call(run)), len(ct.ids))
		ct.glyphs.Call(run, objc.Range{}, objc.ToC(unsafe.Pointer(&ct.ids)))
		ct.positions.Call(run, objc.Range{}, objc.ToC(unsafe.Pointer(&ct.points)))
		for k := range n {
			if ct.ids[k] == 0xFFFF || ct.ids[k] == uint16(space) {
				continue
			}
			out = append(out, placed{opentype.GlyphID(ct.ids[k]), int(ct.points[k].X + 0.5), int(ct.points[k].Y)})
		}
	}
	return out
}
