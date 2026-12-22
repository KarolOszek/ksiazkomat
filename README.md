# Książkomat

Ładne podsumowanie przeczytanych książek, na komputer z Windows 10 lub 11. Zamiast tabelki w Excelu.

**[Pobierz Ksiazkomat.exe](https://github.com/KarolOszek/ksiazkomat/releases/latest/download/Ksiazkomat.exe)** i uruchom. Nic nie trzeba instalować.

## Co potrafi

- Podpowiada książki po kilku literach tytułu albo nazwiska autora i sam uzupełnia gatunek, liczbę stron i okładkę.
- Pokazuje podsumowanie ogólne, roczne i miesięczne.
- Trzyma listę książek do przeczytania i potrafi wylosować następną.
- Wczytuje listę z arkusza Excela (.xlsx) z kolumnami autor, tytuł, seria, tom, rok wydania, stron i miesiąc.
- Zapisuje listę do Excela i robi kopie zapasowe.
- Sam sprawdza, czy jest nowa wersja, i instaluje ją po kliknięciu.

## Gdzie są dane

W folderze `%APPDATA%\Ksiazkomat`: lista `ksiazki.json`, okładki i codzienne kopie z ostatnich 30 dni używania. Aktualizacja ich nie rusza.

## Nowe wydanie

Zakładka **Actions**, potem **Wydanie**, **Run workflow** i numer wersji, na przykład `1.1.0`. GitHub zbuduje plik, a programy użytkowników same pokażą, że jest aktualizacja.

## Baza tytułów

`data/books.tsv.gz` powstaje ze zrzutu [Biblioteki Narodowej](https://data.bn.org.pl/databases) (CC0):

    curl https://data.bn.org.pl/db/institutions/bibs-ksiazka.marc | go run ./cmd/build data/books.tsv.gz
    date -u +%F > data/date.txt

Po odchudzeniu baza ma ok. 24 MB i jest wbudowana w program. Program nigdy nie pobiera całego zrzutu: dociąga tylko nowo skatalogowane książki, zwykle kilkaset kilobajtów tygodniowo. Na żywo szuka też w Open Library i Apple Books.
Kroje pisma Atkinson Hyperlegible Next i Literata są na licencji SIL OFL.
