<?php

declare(strict_types=1);

namespace Workbench\App\Models;

use FusionStack\Laravel\Caching\FlushesResponseCache;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Workbench\Database\Factories\CustomerFactory;

/**
 * @property int $id
 * @property string $full_name
 * @property string $email
 */
final class Customer extends Model
{
    use FlushesResponseCache;

    /** @use HasFactory<CustomerFactory> */
    use HasFactory;

    protected $guarded = [];

    /** @return HasMany<Order, $this> */
    public function orders(): HasMany
    {
        return $this->hasMany(Order::class);
    }

    protected static function newFactory(): CustomerFactory
    {
        return CustomerFactory::new();
    }
}
