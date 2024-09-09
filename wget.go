// Package principal
package main

// Importation des bibliothèques nécessaires
import (
	"bufio"         // Pour lire des fichiers ligne par ligne
	"flag"          // Pour gérer les arguments de ligne de commande
	"fmt"           // Pour l'affichage de messages
	"io"            // Pour les opérations d'entrée/sortie
	"net/http"      // Pour les requêtes HTTP
	"net/url"       // Pour manipuler les URL
	"os"            // Pour les opérations sur le système de fichiers
	"path"          // Pour les opérations sur les chemins de fichiers
	"path/filepath" // Pour manipuler les chemins de fichiers de manière portable
	"regexp"        // Pour les expressions régulières
	"strconv"       // Pour convertir les chaînes de caractères en nombres
	"strings"       // Pour manipuler les chaînes de caractères
	"time"          // Pour les opérations sur le temps

	"github.com/PuerkitoBio/goquery" // Pour le parsing HTML
	"github.com/cheggaaa/pb/v3"      // Pour la barre de progression
)

// Options stocke les arguments de ligne de commande
type Options struct {
	URL          string // URL à télécharger
	Background   bool   // Exécution en arrière-plan
	Rename       string // Nouveau nom pour le fichier téléchargé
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
		logFile, err := os.Create("wget-log") // Création du fichier de log
		if err != nil {
			fmt.Println("Erreur lors de la création du fichier de log:", err)
			return
		}
		defer logFile.Close() // Assure que le fichier sera fermé à la fin
		fmt.Println("Output will be written to ‘wget-log’")
		os.Stdout = logFile // Redirige la sortie standard vers le fichier de log
	}
	// Exécute l'action appropriée en fonction des options
	if opts.Mirror {
		// Télécharge une page web entière en mode miroir
		downloadPage(opts.URL, strings.Split(opts.Reject, ","), strings.Split(opts.Exclude, ","), opts.Destination, opts.ConvertLinks)
	} else if opts.InputFile != "" {
		// Télécharge les fichiers listés dans le fichier d'entrée
		file, err := os.Open(opts.InputFile) // Ouvre le fichier d'entrée
		if err != nil {
			fmt.Println("Erreur lors de l'ouverture du fichier d'entrée:", err)
			return
		}
		defer file.Close()                // Assure que le fichier sera fermé à la fin
		scanner := bufio.NewScanner(file) // Crée un scanner pour lire le fichier ligne par ligne
		for scanner.Scan() {
			// Télécharge chaque fichier spécifié dans le fichier d'entrée
			downloadFile(scanner.Text(), opts.Rename, opts.Destination, opts.RateLimit)
		}
	} else if opts.URL != "" {
		// Télécharge le fichier spécifié par l'URL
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
			homeDir, err := os.UserHomeDir() // Obtient le répertoire personnel de l'utilisateur
			if err != nil {
				fmt.Println("Erreur lors de l'obtention du répertoire personnel:", err)
				return
			}
			destination = filepath.Join(homeDir, destination[1:]) // Remplace ~ par le répertoire personnel
		}
		filePath = filepath.Join(destination, fileName) // Crée le chemin complet du fichier
	}
	// Crée une requête HTTP GET avec un en-tête User-Agent
	client := &http.Client{}
	req, err := http.NewRequest("GET", urlStr, nil) // Crée une nouvelle requête HTTP
	if err != nil {
		fmt.Println("Erreur lors de la création de la requête:", err)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0") // Définit l'en-tête User-Agent
	// Envoie la requête
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("Erreur lors du téléchargement du fichier:", err)
		return
	}
	defer resp.Body.Close() // Assure que la réponse sera fermée à la fin
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Échec du téléchargement de %s: statut %d\n", urlStr, resp.StatusCode)
		return
	}
	file, err := os.Create(filePath) // Crée le fichier de destination
	if err != nil {
		fmt.Println("Erreur lors de la création du fichier:", err)
		return
	}
	defer file.Close() // Assure que le fichier sera fermé à la fin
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
		return 0 // Pas de limite si la chaîne est vide
	}
	re := regexp.MustCompile(`(\d+(?:\.\d+)?)([kKmM])`) // Expression régulière pour détecter les valeurs de débit
	match := re.FindStringSubmatch(rateLimit)
	if len(match) != 3 {
		return 0 // Retourne 0 si la chaîne n'est pas au format attendu
	}
	value, _ := strconv.ParseFloat(match[1], 64) // Convertit la valeur en float64
	unit := strings.ToLower(match[2])            // Convertit l'unité en minuscule
	if unit == "k" {
		value *= 1024 // Conversion de Ko en octets
	} else if unit == "m" {
		value *= 1024 * 1024 // Conversion de Mo en octets
	}
	return int64(value) // Retourne la valeur en octets
}

// rateLimitedReader est un lecteur qui limite le débit de lecture
type rateLimitedReader struct {
	r              io.Reader // Le lecteur sous-jacent
	bytesPerSecond int64     // Limite de débit en octets par seconde
	lastRead       time.Time // Temps du dernier lecture
	bytesRead      int64     // Nombre total d'octets lus
}

// Read implémente l'interface io.Reader pour rateLimitedReader
func (r *rateLimitedReader) Read(p []byte) (int, error) {
	if r.lastRead.IsZero() {
		r.lastRead = time.Now() // Initialise le temps du dernier lecture
	}
	n, err := r.r.Read(p)                                       // Lit les données depuis le lecteur sous-jacent
	r.bytesRead += int64(n)                                     // Met à jour le nombre total d'octets lus
	elapsedTime := time.Since(r.lastRead)                       // Calcule le temps écoulé depuis la dernière lecture
	r.lastRead = time.Now()                                     // Met à jour le temps du dernier lecture
	currentRate := float64(r.bytesRead) / elapsedTime.Seconds() // Calcule la vitesse de lecture actuelle
	if currentRate > float64(r.bytesPerSecond) {
		expectedDuration := time.Duration(float64(r.bytesRead) / float64(r.bytesPerSecond) * float64(time.Second)) // Durée attendue pour maintenir la limite de débit
		sleepDuration := expectedDuration - elapsedTime                                                            // Durée pendant laquelle il faut dormir pour respecter la limite de débit
		if sleepDuration > 0 {
			time.Sleep(sleepDuration) // Attend pour respecter la limite de débit
		}
		r.bytesRead = 0         // Réinitialise le compteur d'octets lus
		r.lastRead = time.Now() // Réinitialise le temps du dernier lecture
	}
	return n, err // Retourne le nombre d'octets lus et l'éventuelle erreur
}

// downloadPage télécharge une page web et ses ressources
func downloadPage(urlStr string, reject, exclude []string, folder string, convertLinks bool) {
	parsedURL, err := url.Parse(urlStr) // Analyse l'URL
	if err != nil {
		fmt.Println("Erreur lors de l'analyse de l'URL:", err)
		return
	}
	domain := parsedURL.Hostname() // Obtient le nom de domaine de l'URL
	newFolder := domain
	if folder != "" {
		newFolder = folder // Utilise le dossier spécifié si fourni
	}
	err = os.MkdirAll(newFolder, os.ModePerm) // Crée le dossier de destination
	if err != nil {
		fmt.Println("Erreur lors de la création du dossier:", err)
		return
	}
	resp, err := http.Get(urlStr) // Effectue une requête HTTP GET pour obtenir la page
	if err != nil {
		fmt.Println("Erreur lors de la requête:", err)
		return
	}
	defer resp.Body.Close()                              // Assure que la réponse sera fermée à la fin
	doc, err := goquery.NewDocumentFromReader(resp.Body) // Analyse le HTML de la page
	if err != nil {
		fmt.Println("Erreur lors de l'analyse HTML:", err)
		return
	}
	// Parcourt les éléments img, link et script et télécharge leurs ressources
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
			resourceURL = resolveURL(resourceURL, urlStr) // Résout l'URL relative en URL absolue
			downloadFile(resourceURL, "", newFolder, "")  // Télécharge la ressource
		}
	})
	fileName := "index.html"
	if convertLinks {
		// Si demandé, convertit les liens dans le HTML pour une utilisation hors ligne
		fileName = "index.html"
		convertHTMLLinks(doc, urlStr)
	}
	downloadFile(urlStr, fileName, newFolder, "") // Télécharge la page principale
}

// shouldReject détermine si l'URL doit être rejetée
func shouldReject(urlStr string, reject, exclude []string) bool {
	for _, r := range reject {
		if strings.HasSuffix(urlStr, r) { // Vérifie les extensions de fichiers à rejeter
			return true
		}
	}
	for _, e := range exclude {
		if strings.Contains(urlStr, e) { // Vérifie les chemins à exclure
			return true
		}
	}
	return false // Retourne false si l'URL ne correspond à aucun critère de rejet
}

// resolveURL résout une URL relative en une URL absolue
func resolveURL(baseURL, refURL string) string {
	parsedBaseURL, err := url.Parse(baseURL) // Analyse l'URL de base
	if err != nil {
		return refURL // Retourne l'URL de référence si l'analyse échoue
	}
	parsedRefURL, err := url.Parse(refURL) // Analyse l'URL de référence
	if err != nil {
		return refURL // Retourne l'URL de référence si l'analyse échoue
	}
	return parsedBaseURL.ResolveReference(parsedRefURL).String() // Résout et retourne l'URL absolue
}

// convertHTMLLinks convertit les liens dans le document HTML pour une utilisation hors ligne
func convertHTMLLinks(doc *goquery.Document, baseURL string) {
	doc.Find("a").Each(func(i int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if href != "" {
			newURL := resolveURL(baseURL, href) // Résout les URL relatives
			s.SetAttr("href", newURL)           // Met à jour l'attribut href
		}
	})
	doc.Find("img").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if src != "" {
			newURL := resolveURL(baseURL, src) // Résout les URL relatives
			s.SetAttr("src", newURL)           // Met à jour l'attribut src
		}
	})
	doc.Find("script").Each(func(i int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if src != "" {
			newURL := resolveURL(baseURL, src) // Résout les URL relatives
			s.SetAttr("src", newURL)           // Met à jour l'attribut src
		}
	})
	fileName := "index.html"
	file, err := os.Create(fileName) // Crée le fichier HTML converti
	if err != nil {
		fmt.Println("Erreur lors de la création du fichier HTML converti:", err)
		return
	}
	defer file.Close()      // Assure que le fichier sera fermé à la fin
	html, err := doc.Html() // Obtient le HTML converti
	if err != nil {
		fmt.Println("Erreur lors de l'obtention du HTML:", err)
		return
	}
	_, err = file.WriteString(html) // Écrit le HTML dans le fichier
	if err != nil {
		fmt.Println("Erreur lors de l'écriture dans le fichier HTML converti:", err)
	}
}
