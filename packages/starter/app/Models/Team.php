<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\TeamFactory;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;

/**
 * @property int $id
 * @property string $name
 * @property string $plan
 */
#[Fillable(['name', 'plan'])]
final class Team extends Model
{
    /** @use HasFactory<TeamFactory> */
    use HasFactory;

    public const array PLANS = ['free', 'pro', 'enterprise'];

    /** @var array<string, mixed> */
    protected $attributes = ['plan' => 'free'];
}
