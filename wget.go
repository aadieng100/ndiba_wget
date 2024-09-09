// Package principal
package main

// Importation des bibliothèques nécessaires
import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/cheggaaa/pb/v3"
)

// Options stocke les arguments de ligne de commande
type Options struct {
	URL          string // URL à télécharger
	Background   bool   // Exécution en arrière-plan
	Rename        string // Nouveau nom pour le fichier téléchargé
	Destination  string // Dossier de destination
	RateLimit    string // Limite de débit
	InputFile    string // Fichier contenant les URLs à télécharger
	Mirror       bool   // Mode miroir
	Reject       string // Extensions de fichiers à rejeter
	Exclude      string // Chemins à exclure
	ConvertLinks bool   // Convertir les liens pour une utilisation hors ligne
}

// Fonction principale
func main() {
	// Analyse les arguments de ligne de commande
	opts := parseArgs()

	// Si l'option de fond est activée, redirige la sortie vers un fichier de log
	if opts.Background {
		logFile, err := os.Create("wget-log")
		if err != nil {
			fmt.Println("Erreur lors de la création du fichier de log:", err)
			return
		}
		defer logFile.Close()
		fmt.Println("Output will be written to ‘wget-log’")
		os.Stdout = logFile
	}

	// Exécute l'action appropriée en fonction des options
	if opts.Mirror {
		downloadPage(opts.URL, strings.Split(opts.Reject, ","), strings.Split(opts.Exclude, ","), opts.Destination, opts.ConvertLinks)
	} else if opts.InputFile != "" {
		file, err := os.Open(opts.InputFile)
		if err != nil {
			fmt.Println("Erreur lors de l'ouverture du fichier d'entrée:", err)
			return
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			downloadFile(scanner.Text(), opts.Rename, opts.Destination, opts.RateLimit)
		}
	} else if opts.URL != "" {
		downloadFile(opts.URL, opts.Rename, opts.Destination, opts.RateLimit)
	} else {
		fmt.Println("Veuillez spécifier une URL ou un fichier d'entrée")
	}
}

// parseArgs analyse les arguments de ligne de commande
func parseArgs() Options {
	opts := Options{}
	// Définition des options de ligne de commande
	flag.BoolVar(&opts.Background, "B", false, "Télécharger le fichier en arrière-plan")
	flag.StringVar(&opts.Rename, "O", "", "Renommer le fichier")
	flag.StringVar(&opts.Destination, "P", "", "Déplacer le fichier téléchargé dans le répertoire spécifié")
	flag.StringVar(&opts.RateLimit, "rate-limit", "", "Limiter la vitesse de téléchargement")
	flag.StringVar(&opts.InputFile, "i", "", "Télécharger plusieurs fichiers à partir d'un fichier")
	flag.BoolVar(&opts.Mirror, "mirror", false, "Miroir du site web")
	flag.StringVar(&opts.Reject, "R", "", "Liste des suffixes de fichiers à éviter")
	flag.StringVar(&opts.Exclude, "X", "", "Liste des chemins à exclure")
	flag.BoolVar(&opts.ConvertLinks, "convert-links", false, "Convertir les liens pour une utilisation hors ligne")
	flag.Parse()

	// Si un argument non-option est fourni, il est considéré comme l'URL
	if flag.NArg() > 0 {
		opts.URL = flag.Arg(0)
	}

	// Vérification qu'une URL ou un fichier d'entrée est fourni
	if opts.URL == "" && opts.InputFile == "" {
		fmt.Println("Veuillez fournir une URL ou un fichier d'entrée")
		os.Exit(1)
	}

	return opts
}

// printInfo affiche les informations de démarrage
func printInfo() {
	fmt.Println("start at:", time.Now().Format("2006-01-02 15:04:05"))
}

// downloadFile télécharge un fichier depuis une URL
func downloadFile(urlStr, rename, destination, rateLimit string) {
	// Détermine le nom du fichier
	fileName := path.Base(urlStr)
	if fileName == "" {
		fmt.Printf("Aucun nom de fichier trouvé dans %s\n", urlStr)
		fileName = "fichier_par_defaut.ext"
	}

	// Utilise le nouveau nom si spécifié
	if rename != "" {
		fileName = rename
	}

	// Construit le chemin complet du fichier
	filePath := fileName
	if destination != "" {
		if strings.HasPrefix(destination, "~") {
			homeDir, err := os.UserHomeDir()
			if err != nil {
				fmt.Println("Erreur lors de l'obtention du répertoire personnel:", err)
				return
			}
			destination = filepath.Join(homeDir, destination[1:])
		}
		filePath = filepath.Join(destination, fileName)
	}

	// Crée une requête HTTP GET avec un en-tête User-Agent
	client := &http.Client{}
	req, err := http.NewRequest("GET", urlStr, nil)
	if err != nil {
		fmt.Println("Erreur lors de la création de la requête:", err)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	// Envoie la requête
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("Erreur lors du téléchargement du fichier:", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Échec du téléchargement de %s: statut %d\n", urlStr, resp.StatusCode)
		return
	}

	file, err := os.Create(filePath)
	if err != nil {
		fmt.Println("Erreur lors de la création du fichier:", err)
		return
	}
	defer file.Close()

	// Taille du fichier
	size, _ := strconv.Atoi(resp.Header.Get("Content-Length"))

	// Affiche les informations de téléchargement
	printInfo()
	fmt.Printf("sending request, awaiting response... %d [%s]\n", resp.StatusCode, resp.Status)
	fmt.Printf("content size: %s [~%.2f MB]\n", resp.Header.Get("Content-Length"), float64(size)/1000000)
	fmt.Printf("saving file to: %s\n", filePath)

	// Crée une barre de progression
	bar := pb.Full.Start64(int64(size))
	barReader := bar.NewProxyReader(resp.Body)

	// Parse la limite de débit
	bytesPerSecond := parseRateLimit(rateLimit)

	// Copie les données avec limitation de débit
	if bytesPerSecond > 0 {
		_, err = io.Copy(file, &rateLimitedReader{r: barReader, bytesPerSecond: bytesPerSecond})
	} else {
		_, err = io.Copy(file, barReader)
	}
	if err != nil {
		fmt.Println("Erreur lors de l'écriture dans le fichier:", err)
		return
	}

	// Termine la barre de progression
	bar.Finish()

	// Affiche la fin du téléchargement
	fmt.Printf("\nDownload [%s]\n", urlStr)
	fmt.Printf("finished at: %s\n", time.Now().Format("2006-01-02 15:04:05"))
}

// parseRateLimit analyse la chaîne de limite de débit et la convertit en octets par seconde
func parseRateLimit(rateLimit string) int64 {
	if rateLimit == "" {
		return 0
	}

	re := regexp.MustCompile(`(\d+(?:\.\d+)?)([kKmM])`)
	match := re.FindStringSubmatch(rateLimit)
	if len(match) != 3 {
		return 0
	}
	value, _ := strconv.ParseFloat(match[1], 64)
	unit := strings.ToLower(match[2])

	if unit == "k" {
		value *= 1024
	} else if unit == "m" {
		value *= 1024 * 1024
	}
	return int64(value)
}

// rateLimitedReader est un lecteur qui limite le débit de lecture
type rateLimitedReader struct {
	r              io.Reader
	bytesPerSecond int64
	lastRead       time.Time
	bytesRead      int64
}

// Read implémente l'interface io.Reader pour rateLimitedReader
func (r *rateLimitedReader) Read(p []byte) (int, error) {
	if r.lastRead.IsZero() {
		r.lastRead = time.Now()
	}

	n, err := r.r.Read(p)
	r.bytesRead += int64(n)

	elapsedTime := time.Since(r.lastRead)
	r.lastRead = time.Now()

	currentRate := float64(r.bytesRead) / elapsedTime.Seconds()

	if currentRate > float64(r.bytesPerSecond) {
		expectedDuration := time.Duration(float64(r.bytesRead) / float64(r.bytesPerSecond) * float64(time.Second))
		sleepDuration := expectedDuration - elapsedTime
		if sleepDuration > 0 {
			time.Sleep(sleepDuration)
		}
		r.bytesRead = 0
		r.lastRead = time.Now()
	}

	return n, err
}

// downloadPage télécharge une page web et ses ressources
func downloadPage(urlStr string, reject, exclude []string, folder string, convertLinks bool) {
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		fmt.Println("Erreur lors de l'analyse de l'URL:", err)
		return
	}

	domain := parsedURL.Hostname()
	newFolder := domain
	if folder != "" {
		newFolder = folder
	}

	err = os.MkdirAll(newFolder, os.ModePerm)
	if err != nil {
		fmt.Println("Erreur lors de la création du dossier:", err)
		return
	}

	resp, err := http.Get(urlStr)
	if err != nil {
		fmt.Println("Erreur lors de la requête:", err)
		return
	}
	defer resp.Body.Close()

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		fmt.Println("Erreur lors de l'analyse HTML:", err)
		return
	}

	doc.Find("img, link, script").Each(func(i int, s *goquery.Selection) {
		var resourceURL string

		if tagName := goquery.NodeName(s); tagName == "img" {
			resourceURL, _ = s.Attr("src")
		} else if tagName == "link" {
			resourceURL, _ = s.Attr("href")
		} else if tagName == "script" {
			resourceURL, _ = s.Attr("src")
		}

		if resourceURL != "" && !shouldReject(resourceURL, reject, exclude) {
			resourceURL = resolveURL(resourceURL, urlStr)
			downloadFile(resourceURL, "", newFolder, "")
		}
	})

	fileName := "index.html"
	if convertLinks {
		fileName = "index.html"
		convertHTMLLinks(doc, urlStr)
	}
	downloadFile(urlStr, fileName, newFolder, "")
}

// shouldReject détermine si l'URL doit être rejetée
func shouldReject(urlStr string, reject, exclude []string) bool {
	for _, r := range reject {
		if strings.HasSuffix(urlStr, r) {
			return true
		}
	}
	for _, e := range exclude {
		if strings.Contains(urlStr, e) {
			return true
		}
	}
	return false
}

// resolveURL résout une URL relative en une URL absolue
func resolveURL(baseURL, refURL string) string {
	parsedBaseURL, err := url.Parse(baseURL)
	if err != nil {
		return refURL
	}
	parsedRefURL, err := url.Parse(refURL)
	if err != nil {
		return refURL
	}
	return parsedBaseURL.ResolveReference(parsedRefURL).String()
}

// convertHTMLLinks convertit les liens dans le document HTML pour une utilisation hors ligne
func convertHTMLLinks(doc *goquery.Document, baseURL string) {
	doc.Find("a").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if href != "" {
			newURL := resolveURL(baseURL, href)
			s.SetAttr("href", newURL)
		}
	})
	doc.Find("img").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if src != "" {
			newURL := resolveURL(baseURL, src)
			s.SetAttr("src", newURL)
		}
	})
	doc.Find("script").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if src != "" {
			newURL := resolveURL(baseURL, src)
			s.SetAttr("src", newURL)
		}
	})

	fileName := "index.html"
	file, err := os.Create(fileName)
	if err != nil {
		fmt.Println("Erreur lors de la création du fichier HTML converti:", err)
		return
	}
	defer file.Close()

	html, err := doc.Html()
	if err != nil {
		fmt.Println("Erreur lors de l'obtention du HTML:", err)
		return
	}

	_, err = file.WriteString(html)
	if err != nil {
		fmt.Println("Erreur lors de l'écriture dans le fichier HTML converti:", err)
	}
}
