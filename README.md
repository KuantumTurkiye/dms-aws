# Dijital Üyelik Kartı Otomasyon Sistemi

## Akış

Not: Her form doldurulduğunda Main function invoke edilecek. CheckEmpty ve CheckCopies arayüzden çağrılacak.


Main:
 1. Son eklenen satırı al, "row"
 2. sheet ve row değişkenleri ile RemoveCopy fonksiyonunu çağır, dönülen değeri "has_removed" değişkeninde tut.
 3. Eğer has_removed False ise 
    3.2. sheet ve row bilgileriyle SendCard fonksiyonunu çağır.
 
 
RemoveCopy(sheet, row):
 1. row üzerinden eposta bilgisini al, "new_email"
 2. row dışında kalan bütün satırlar üzerinden döngü kur:
    2.1 Eğer satırdaki eposta ile "new_email" birbirine eşitse,
        2.1.1. row satırını sil.
	       2.1.2. new_email ile bilgi maili at.
	       2.1.3. True return et.
	2.2 Aksi taktirde sıradaki satıra geç.
 3. False return et.


SendCard(sheet, row):
 1. row üzerinden gerekli bilgileri al, "new_email", "new_name", "new_surname"
 2. sheet üzerinden bütün ID'lere bakıp en yüksek değerli olanı tespit et, "max_id"
 3. Atanacak ID'yi hazırla, new_id = max_id + 1
 4. new_id, new_name ve new_surname değeri ile DÜK pdf'i oluştur.
 5. DÜK pdf'i new_email ile mail gönder. 
    5.1 Eposta gönderimi başarılı ise 
	    5.1.1. row ile "new_id" değerini ID sütununa kaydet.
	    5.1.2. başarı yanıtı döndür.
    5.2 Eposta gönderimi başarısız ise 
	    5.1.1. Hatalı bilgilerin aktarıldığı sheeti aç, "error_sheet"
	    5.1.2. row'daki bütün bilgileri error_sheet'e son satıra kopyala.
	    5.1.3. sheet'teki row satırındaki bütün bilgileri sil.
	    5.1.4. hata yanıtı döndür. 
 

CheckEmptyID(sheet):
 1. Bütün tablo üzerinden döngü:
    1.1 Satırda ID eksik ise satırı sakla, "row".
	1.2 sheet, row bilgileriyle SendCard fonksiyonunu çağır. 


CheckCopies(sheet):
 1. Tablodaki satırlar üzerinden döngü kur, "current_row"
    1.1 current_row'daki eposta bilgisini al, "current_email"
	1.2 Tablodaki current_row'un altında kalan bütün satırlar üzerinden döngü kur, "other_row"
	    1.2.1. other_row'daki eposta bilgisini al, "other_email"
	    1.2.2. Eğer current_email ile other_email aynı ise
		   1.2.2.1. other_row'u işaretle
 2. İşaretli satırları sil.

