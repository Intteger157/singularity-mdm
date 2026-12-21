package legacyfiles

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"gorm.io/gorm"
)

func ValidName(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00")
}

func openCustomerRoot(filesDirectory, directory string, allowSharedRoot bool) (*os.Root, error) {
	root, err := os.OpenRoot(filesDirectory)
	if err != nil {
		return nil, err
	}
	if directory == "" && allowSharedRoot {
		return root, nil
	}
	defer root.Close()
	if err := checkPath(root, directory); err != nil {
		return nil, err
	}
	return root.OpenRoot(directory)
}

func checkPath(root *os.Root, name string) error {
	if !ValidName(name) {
		return fs.ErrPermission
	}
	// A symlink within the shared mount can point at a different tenant.
	var prefix string
	for _, component := range strings.Split(name, "/") {
		prefix = path.Join(prefix, component)
		info, err := root.Lstat(prefix)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fs.ErrPermission
		}
	}
	return nil
}

type customer struct {
	ID        int
	Directory string
	Master    bool
}

func readCustomers(tx *gorm.DB) ([]customer, bool, error) {
	var customers []customer
	err := tx.Raw("SELECT id, COALESCE(filesdir, '') AS directory, master FROM customers ORDER BY id").Scan(&customers).Error
	single := len(customers) == 1 && customers[0].ID == 1
	return customers, single, err
}

func withinDirectory(name, directory string) bool {
	return name == directory || strings.HasPrefix(name, directory+"/")
}

func validateTenantPath(customers []customer, owner customer, filename string) error {
	// Case-insensitive comparison covers Windows hosts and shared volumes.
	directory := strings.ToLower(owner.Directory)
	name := strings.ToLower(filename)
	for _, other := range customers {
		if other.ID == owner.ID || other.Directory == "" {
			continue
		}
		otherDir := strings.ToLower(other.Directory)
		if (directory == "" && withinDirectory(name, otherDir)) ||
			(directory != "" && (withinDirectory(directory, otherDir) || withinDirectory(otherDir, directory))) {
			return fmt.Errorf("customer %d path overlaps customer %d directory", owner.ID, other.ID)
		}
	}
	return nil
}
