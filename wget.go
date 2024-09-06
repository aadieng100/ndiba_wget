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
	URL         string // URL à télécharger
	Background  bool   // Exécution en arrière-plan
	Rename      string // Nouveau nom pour le fichier téléchargé
	Destination string // Dossier de destination
	RateLimit   string // Limite de débit
	InputFile   string // Fichier contenant les URLs à télécharger
	Mirror      bool   // Mode miroir
	Reject      string // Extensions de fichiers à rejeter
	Exclude     string // Chemins à exclure
}

// Fonction principale
func main() {
	if len(os.Args) != 3 {
        fmt.Println("Usage: go run . <URL>")
        return
    }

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
		os.Stdout = logFile
	}

	// Affiche les informations de démarrage
	// printInfo()

	// Exécute l'action appropriée en fonction des options
	if opts.Mirror {
		// Mode miroir : télécharge la page et ses ressources
		downloadPage(opts.URL, strings.Split(opts.Reject, ","), strings.Split(opts.Exclude, ","), opts.Destination)
	} else if opts.InputFile != "" {
		// Téléchargement multiple à partir d'un fichier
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
		// Téléchargement d'un fichier unique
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

// downloadFile télécharge un fichier à partir d'une URL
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
		// Gère l'expansion du tilde (~) dans le chemin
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

	
	// Envoie une requête HTTP GET
	resp, err := http.Get(urlStr)
	if err != nil {
		fmt.Println("Erreur lors du téléchargement du fichier:", err)
		return
	}
	defer resp.Body.Close()
	
	// Vérifie le code de statut HTTP
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Échec du téléchargement de %s\n", urlStr)
		return
	}
	
	// Crée le fichier local
	file, err := os.Create(filePath)
	if err != nil {
		fmt.Println("Erreur lors de la création du fichier:", err)
		return
	}
	defer file.Close()
	
	// Obtient la taille du fichier
	size, _ := strconv.Atoi(resp.Header.Get("Content-Length"))
	// Affiche les informations de téléchargement
	printInfo()
	fmt.Printf("sending request, awaiting response... %d [%s]\n", resp.StatusCode, resp.Status)
	fmt.Printf("content size: %s [~%.2f MB]\n", resp.Header.Get("Content-Length"), float64(size)/1000000)
	fmt.Printf("saving file to : %s\n", filePath)

	// Crée une barre de progression
	bar := pb.Full.Start64(int64(size))
	barReader := bar.NewProxyReader(resp.Body)

	// Parse la limite de débit
	bytesPerSecond := parseRateLimit(rateLimit)

	// Copie les données avec ou sans limitation de débit
	if bytesPerSecond > 0 {
		_, err = io.Copy(file, &rateLimitedReader{r: barReader, bytesPerSecond: bytesPerSecond})
	} else {
		_, err = io.Copy(file, barReader)
	}

	if err != nil {
		fmt.Println("Erreur lors de l'écriture dans le fichier:", err)
		return
	}

	bar.Finish()

	fmt.Printf("\nDownload [%s]\n", urlStr)
	fmt.Printf("finished at : %s\n", time.Now().Format("2006-01-02 15:04:05"))
}

// parseRateLimit analyse la chaîne de limite de débit et la convertit en octets par seconde
func parseRateLimit(rateLimit string) int64 {
	if rateLimit == "" {
		return 0
	}

	// Utilise une expression régulière pour extraire la valeur et l'unité
	re := regexp.MustCompile(`(\d+(?:\.\d+)?)([kKmM])`)
	match := re.FindStringSubmatch(rateLimit)

	if len(match) != 3 {
		return 0
	}

	value, _ := strconv.ParseFloat(match[1], 64)
	unit := strings.ToLower(match[2])

	// Convertit en octets par seconde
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

	// Calcule la durée attendue pour la lecture actuelle
	expectedDuration := time.Duration(float64(r.bytesRead) / float64(r.bytesPerSecond) * float64(time.Second))
	actualDuration := time.Since(r.lastRead)

	// Si la lecture a été trop rapide, attend pour respecter la limite de débit
	if actualDuration < expectedDuration {
		time.Sleep(expectedDuration - actualDuration)
	}

	return n, err
}

// downloadPage télécharge une page web et ses ressources
func downloadPage(urlStr string, reject, exclude []string, folder string) {
	// Parse l'URL de la page
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		fmt.Println("Erreur lors de l'analyse de l'URL:", err)
		return
	}

	// Détermine le dossier de destination
	domain := parsedURL.Hostname()
	newFolder := domain
	if folder != "" {
		newFolder = folder
	}

	// Crée le dossier de destination
	err = os.MkdirAll(newFolder, os.ModePerm)
	if err != nil {
		fmt.Println("Erreur lors de la création du répertoire:", err)
		return
	}

	// Télécharge la page HTML
	resp, err := http.Get(urlStr)
	if err != nil {
		fmt.Println("Erreur lors de la récupération de la page:", err)
		return
	}
	defer resp.Body.Close()

	// Parse le HTML
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		fmt.Println("Erreur lors de l'analyse HTML:", err)
		return
	}

	// Parcourt tous les éléments avec des ressources liées
	doc.Find("link, img, script").Each(func(i int, s *goquery.Selection) {
		var attr string
		if s.Is("link") {
			attr = "href"
		} else {
			attr = "src"
		}

		src, exists := s.Attr(attr)
		if !exists {
			return
		}

		// Convertit l'URL relative en URL absolue
		absoluteURL, err := url.Parse(src)
		if err != nil {
			fmt.Printf("Erreur lors de l'analyse de l'URL %s: %v\n", src, err)
			return
		}

		absoluteURL = parsedURL.ResolveReference(absoluteURL)

		// Vérifie si l'URL doit être exclue ou rejetée
		if isExcluded(absoluteURL.Path, exclude) || isRejected(absoluteURL.Path, reject) {
			return
		}

		// Télécharge la ressource
		localPath := mirrorDownload(absoluteURL.String(), newFolder, exclude)
		if localPath != "" {
			relPath, _ := filepath.Rel(newFolder, localPath)
			s.SetAttr(attr, relPath)
		}
	})

	// Obtient le contenu HTML modifié
	htmlContent, err := doc.Html()
	if err != nil {
		fmt.Println("Erreur lors de l'obtention du contenu HTML:", err)
		return
	}

	// Sauvegarde la page HTML modifiée
	err = savePage(htmlContent, newFolder, "index.html")
	if err != nil {
		fmt.Println("Erreur lors de la sauvegarde de la page:", err)
	}
}

// isExcluded vérifie si un chemin est exclu
func isExcluded(path string, exclude []string) bool {
	for _, e := range exclude {
		if strings.HasPrefix(path, e) {
			return true
		}
	}
	return false
}

// isRejected vérifie si un chemin est rejeté
func isRejected(path string, reject []string) bool {
	for _, r := range reject {
		if strings.HasSuffix(path, r) {
			return true
		}
	}
	return false
}

// mirrorDownload télécharge un fichier en mode miroir
func mirrorDownload(urlStr, folder string, exclude []string) string {
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		fmt.Printf("Erreur lors de l'analyse de l'URL %s: %v\n", urlStr, err)
		return ""
	}

	// Vérifie si le chemin est exclu
	for _, e := range exclude {
		if strings.HasPrefix(parsedURL.Path, e) {
			fmt.Printf("Exclu %s car il correspond au modèle d'exclusion: %s\n", urlStr, e)
			return ""
		}
	}

	// Construit le chemin local
	localFolder := filepath.Join(folder, filepath.Dir(parsedURL.Path))
	fileName := filepath.Base(parsedURL.Path)
	if fileName == "" || fileName == "." {
		fileName = "index.html"
	}
	localFilename := filepath.Join(localFolder, fileName)

	// Crée le dossier local
	err = os.MkdirAll(localFolder, os.ModePerm)
	if err != nil {
		fmt.Printf("Erreur lors de la création du répertoire %s: %v\n", localFolder, err)
		return ""
	}

	// Télécharge le fichier
	resp, err := http.Get(urlStr)
	if err != nil {
		fmt.Printf("Erreur lors du téléchargement de %s: %v\n", urlStr, err)
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Échec du téléchargement de %s: code de statut %d\n", urlStr, resp.StatusCode)
		return ""
	}

	// Crée le fichier local
	file, err := os.Create(localFilename)
	if err != nil {
		fmt.Printf("Erreur lors de la création du fichier %s: %v\n", localFilename, err)
		return ""
	}
	defer file.Close()

	// Copie le contenu de la réponse dans le fichier local
	_, err = io.Copy(file, resp.Body)
	if err != nil {
		fmt.Printf("Erreur lors de l'écriture dans le fichier %s: %v\n", localFilename, err)
		return ""
	}

	return localFilename
}

// savePage sauvegarde le contenu d'une page dans un fichier
func savePage(content, folder, filename string) error {
	// Construit le chemin complet du fichier
	path := filepath.Join(folder, filename)

	// Écrit le contenu dans le fichier
	return os.WriteFile(path, []byte(content), 0644)
}
